package cursor_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestExampleCodecAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("APIQUERY_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("APIQUERY_TEST_DATABASE_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close(context.Background()) })
	if _, err = connection.Exec(ctx, `CREATE TEMP TABLE orders (
		id text PRIMARY KEY, created_at timestamptz NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	// b and c share a timestamp, so only the id tie-breaker orders them.
	if _, err = connection.Exec(ctx, `INSERT INTO orders VALUES
		('a', '2026-01-01T00:00:00Z'), ('c', '2026-01-02T00:00:00Z'),
		('b', '2026-01-02T00:00:00Z'), ('d', '2026-01-02T00:00:00.5Z'),
		('e', '2026-01-03T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	schema, err := keysetSchema()
	if err != nil {
		t.Fatal(err)
	}
	codec, err := keysetCodec()
	if err != nil {
		t.Fatal(err)
	}

	var pages [][]string
	token := ""
	for range 5 {
		page, err := keysetOrders(ctx, connection, schema, codec, token)
		if err != nil {
			t.Fatalf("page %d: %v", len(pages)+1, err)
		}
		ids := make([]string, 0, len(page.Items))
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		pages = append(pages, ids)
		if page.Meta.HasPrevious || page.Meta.PreviousCursor != "" {
			t.Fatalf("page %d offers a previous page the example cannot serve", len(pages))
		}
		if !page.Meta.HasNext {
			if page.Meta.NextCursor != "" {
				t.Fatal("last page has a next cursor")
			}
			break
		}
		token = page.Meta.NextCursor
		// Rows inserted before the cursor position must not shift later pages.
		if len(pages) == 1 {
			if _, err := connection.Exec(ctx, `INSERT INTO orders VALUES ('0', '2025-12-31T00:00:00Z')`); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := [][]string{{"a", "b"}, {"c", "d"}, {"e"}}
	if !slices.EqualFunc(pages, want, slices.Equal[[]string]) {
		t.Fatalf("pages = %v, want %v", pages, want)
	}

	tampered := []byte(token)
	tampered[len(tampered)/2] ^= 1
	if _, err := keysetOrders(ctx, connection, schema, codec, string(tampered)); err == nil {
		t.Fatal("tampered cursor was accepted")
	}
}
