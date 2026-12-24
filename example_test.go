package postgres_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/andywang2011/go-postgres"
)

func ExampleNewDB() {
	cfg := postgres.ConfigDefault()
	cfg.Address = "127.0.0.1:1" // nothing listens here
	cfg.Username = "app"
	cfg.Password = "from your secret store"
	cfg.Database = "orders"

	db, err := postgres.NewDB(context.Background(), cfg)
	if err != nil {
		fmt.Println("unavailable")
		return
	}
	defer func() { _ = db.Close() }()
	fmt.Println("ok")
	// Output: unavailable
}

func ExampleConfig_Validate() {
	cfg := postgres.Config{DSN: "postgres://app:pw@db.example.com/orders?sslmode=require"}
	err := cfg.Validate()
	fmt.Println(errors.Is(err, postgres.ErrInvalidConfig))
	// Output: true
}
