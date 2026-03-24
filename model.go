package main

import "time"

type FileRecord struct {
    ID           int64
    ProviderName string
    ProviderCode string
    FileName     string
    AsOfDate     time.Time
    AsOfTime     *time.Time // nullable
    NumRows      int
    NumColumns   int
    FileModified time.Time
}

type Provider struct {
	Code        string
	DisplayName string
}
