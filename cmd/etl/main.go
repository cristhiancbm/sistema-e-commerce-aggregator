package main

import (
	"fmt"
	"os"

	"sistema-e-commerce-aggregator/internal/config"
	"sistema-e-commerce-aggregator/internal/etl"
)

func main() {
	cfg := config.Load()

	if err := etl.Run(&cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Proyecto Go listo para iniciar")
}
