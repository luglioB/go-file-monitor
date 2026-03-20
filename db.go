package main

import (
    "context"
    "os"

    "github.com/jackc/pgx/v5"
)

func connectDB() (*pgx.Conn, error) {
    return pgx.Connect(context.Background(), os.Getenv("DATABASE_URL"))
}

func fetchFiles(conn *pgx.Conn) ([]FileRecord, error) {
    rows, err := conn.Query(context.Background(), `
        SELECT 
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
        ORDER BY rdfi.as_of_date DESC, rdfi.as_of_time DESC
        LIMIT 50
    `)
    if err != nil {
        return nil, err
    }
    defer rows.Close()

    var results []FileRecord

    for rows.Next() {
        var r FileRecord

        err := rows.Scan(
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
            return nil, err
        }

        results = append(results, r)
    }

    return results, nil
}