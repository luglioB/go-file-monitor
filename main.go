package main

import (
    "log"

    "github.com/joho/godotenv"
    tea "github.com/charmbracelet/bubbletea"
)

func main() {
    err := godotenv.Load()
    if err != nil {
        log.Println("No .env file found")
    }

    p := tea.NewProgram(initialModel())

    if _, err := p.Run(); err != nil {
        log.Fatal(err)
    }
}