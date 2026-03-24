package main

import (
    "context"
    "os"
    "encoding/json"
    "time"
    "github.com/jackc/pgx/v5"
)

func connectDB() (*pgx.Conn, error) {
    return pgx.Connect(context.Background(), os.Getenv("DATABASE_URL"))
}

func fetchProviders(conn *pgx.Conn) ([]Provider, error) {
	rows, err := conn.Query(context.Background(), `
		SELECT code, display_name
		FROM data_providers
		WHERE active = true
		ORDER BY display_name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	providers := []Provider{
		{Code: "", DisplayName: "ALL"},
	}

	for rows.Next() {
		var p Provider
		if err := rows.Scan(&p.Code, &p.DisplayName); err != nil {
			return nil, err
		}
		providers = append(providers, p)
	}

	return providers, nil
}

func fetchFiles(conn *pgx.Conn, provider string, limit int, offset int) ([]FileRecord, int, error) {

    var total int
    err := conn.QueryRow(context.Background(), `
        SELECT COUNT(*)
        FROM raw_data_file_index rdfi
        JOIN data_providers dp ON dp.id = rdfi.provider_id
        WHERE dp.code = $1
    `, provider).Scan(&total)

    if err != nil {
        return nil, 0, err
    }

    rows, err := conn.Query(context.Background(), `
        SELECT 
            rdfi.id,
            dp.display_name,
            dp.code,
            rdfi.file_name,
            rdfi.as_of_date,
            rdfi.as_of_time,
            rdfi.num_rows,
            rdfi.num_columns,
            rdfi.file_last_modified_at
        FROM raw_data_file_index rdfi
        JOIN data_providers dp ON dp.id = rdfi.provider_id
        WHERE ($1 = '' OR dp.code = $1)
        ORDER BY rdfi.as_of_date DESC, rdfi.as_of_time DESC
        LIMIT $2 OFFSET $3
    `, provider, limit, offset)

    if err != nil {
        return nil, 0, err
    }
    defer rows.Close()

    var results []FileRecord

    for rows.Next() {
        var r FileRecord
        err := rows.Scan(
            &r.ID,
            &r.ProviderName,
            &r.ProviderCode,
            &r.FileName,
            &r.AsOfDate,
            &r.AsOfTime,
            &r.NumRows,
            &r.NumColumns,
            &r.FileModified,
        )
        if err != nil {
            return nil, 0, err
        }
        results = append(results, r)
    }

    return results, total, nil
}

func fetchRawData(conn *pgx.Conn, fileID int64, asOfDate time.Time, limit int, offset int) ([]string, int, error) {
    var total int
    err := conn.QueryRow(context.Background(), `
        SELECT COUNT(*)
        FROM raw_data
        WHERE file_id = $1 AND as_of_date = $2
    `, fileID, asOfDate).Scan(&total)
    if err != nil {
        return nil, 0, err
    }

    rows, err := conn.Query(context.Background(), `
        SELECT record::text
        FROM raw_data
        WHERE file_id = $1 AND as_of_date = $2
        ORDER BY id
        LIMIT $3 OFFSET $4
    `, fileID, asOfDate, limit, offset)
    if err != nil {
        return nil, 0, err
    }
    defer rows.Close()

    var results []string
    for rows.Next() {
        var r string
        if err := rows.Scan(&r); err != nil {
            return nil, 0, err
        }
        results = append(results, r)
    }
    return results, total, nil
}

func fetchRawDataMap(conn *pgx.Conn, fileID int64, asOfDate time.Time, limit, offset int) ([]map[string]interface{}, int, error) {
	var total int
	err := conn.QueryRow(context.Background(), `
		SELECT COUNT(*)
		FROM raw_data
		WHERE file_id = $1 AND as_of_date = $2
	`, fileID, asOfDate).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, err := conn.Query(context.Background(), `
		SELECT record::text
		FROM raw_data
		WHERE file_id = $1 AND as_of_date = $2
		ORDER BY id
		LIMIT $3 OFFSET $4
	`, fileID, asOfDate, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var recText string
		if err := rows.Scan(&recText); err != nil {
			return nil, 0, err
		}
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(recText), &m); err != nil {
			return nil, 0, err
		}
		results = append(results, m)
	}

	return results, total, nil
}