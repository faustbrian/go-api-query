package cursor_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"time"

	apiquery "github.com/faustbrian/go-api-query/v5"
	apiquerypostgres "github.com/faustbrian/go-api-query/v5/adapters/postgres"
	"github.com/faustbrian/go-api-query/v5/cursor"
	"github.com/jackc/pgx/v5"
)

// order is one row of the example's orders table.
type order struct {
	ID        string
	CreatedAt time.Time
}

// keysetOrders serves one keyset page of orders, sorted by created_at then the
// unique id tie-breaker. token is the client's page[after] value, empty for the
// first page. It fetches one extra row to learn whether a next page exists and
// encodes the next cursor from the last returned row.
func keysetOrders(
	ctx context.Context,
	connection *pgx.Conn,
	schema *apiquery.Schema,
	codec *cursor.Codec,
	token string,
) (cursor.Page[order], error) {
	plan, err := apiquery.Compile(ctx, schema, apiquery.Request{
		Page: apiquery.PageRequest{Mode: apiquery.PageCursor, After: token},
	}, apiquery.CompileOptions{CursorDecoder: codec})
	if err != nil {
		return cursor.Page[order]{}, err
	}
	compiler, err := apiquerypostgres.NewCompiler(apiquerypostgres.Mapping{
		Fields: map[string]string{"id": "orders.id", "created_at": "orders.created_at"},
		Sorts:  map[string]string{"id": "orders.id", "created_at": "orders.created_at"},
	})
	if err != nil {
		return cursor.Page[order]{}, err
	}
	parts, err := compiler.Compile(plan)
	if err != nil {
		return cursor.Page[order]{}, err
	}

	arguments := make([]any, 0, len(parts.Arguments)+2)
	for _, argument := range parts.Arguments {
		arguments = append(arguments, argument.String())
	}
	conditions := []string{"TRUE"}
	if parts.Where != "" {
		conditions = append(conditions, parts.Where)
	}
	if state := plan.Cursor(); state != nil {
		// The decoded positions follow the plan's sorts: created_at, then id.
		// This example only pages forward; a backward cursor reverses both the
		// comparison and the ORDER BY, then restores canonical order.
		if state.Direction != cursor.Forward {
			return cursor.Page[order]{}, fmt.Errorf("backward cursors are not served here")
		}
		arguments = append(arguments, state.Positions[0].String(), state.Positions[1].String())
		conditions = append(conditions, fmt.Sprintf("(orders.created_at, orders.id) > ($%d, $%d)",
			len(arguments)-1, len(arguments)))
	}
	query := "SELECT orders.id, orders.created_at FROM orders WHERE " + strings.Join(conditions, " AND ") +
		" ORDER BY " + parts.OrderBy + fmt.Sprintf(" LIMIT %d", plan.Page().Size+1)

	rows, err := connection.Query(ctx, query, arguments...)
	if err != nil {
		return cursor.Page[order]{}, err
	}
	orders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[order])
	if err != nil {
		return cursor.Page[order]{}, err
	}
	hasNext := len(orders) > plan.Page().Size
	if hasNext {
		orders = orders[:plan.Page().Size]
	}
	// hasPrevious stays false: this example rejects backward cursors above, so
	// it must not hand out a previous-page cursor that it would refuse.
	return cursor.BuildPage(orders, false, hasNext,
		func(item order, direction cursor.Direction) (string, error) {
			return codec.Encode(cursor.Payload{
				SchemaRevision: plan.SchemaRevision(),
				Direction:      direction,
				Sorts:          plan.Sorts(),
				Positions: []apiquery.Value{
					apiquery.TimeValue(item.CreatedAt), apiquery.StringValue(item.ID),
				},
				ExpiresAt: time.Now().Add(time.Hour),
			})
		})
}

func keysetSchema() (*apiquery.Schema, error) {
	return apiquery.NewSchema(apiquery.SchemaConfig{
		Resource: "orders", Revision: "orders-v1",
		Fields: []apiquery.FieldDefinition{
			{Name: "id", Type: apiquery.TypeString, Required: true},
			{Name: "created_at", Type: apiquery.TypeTime, Required: true},
		},
		Sorts: []apiquery.SortDefinition{
			{Name: "created_at", Type: apiquery.TypeTime},
			{Name: "id", Type: apiquery.TypeString, TieBreaker: true},
		},
		DefaultSort: []apiquery.SortTerm{
			{Name: "created_at", Direction: apiquery.Ascending},
			{Name: "id", Direction: apiquery.Ascending},
		},
		Pagination: apiquery.PaginationDefinition{Cursor: true, DefaultPageSize: 2},
	})
}

func keysetCodec() (*cursor.Codec, error) {
	// Load the secret from your secret store; a random one invalidates every
	// cursor on restart.
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	keys, err := cursor.NewKeyring(cursor.Key{ID: "2026-12", Secret: secret})
	if err != nil {
		return nil, err
	}
	return cursor.NewCodec(cursor.Config{
		Version: "orders-v1", Keys: keys, MaxEncodedBytes: 1024,
		MaxPositions: 2, MaxTTL: 24 * time.Hour,
	})
}

// ExampleCodec pages through a PostgreSQL table with encrypted keyset cursors
// and pgx. It needs a database, so it is compiled but not run; set
// DATABASE_URL to try it. TestExampleCodecAgainstPostgres runs the same code.
func ExampleCodec() {
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Println(err)
		return
	}
	defer func() { _ = connection.Close(ctx) }()
	schema, err := keysetSchema()
	if err != nil {
		fmt.Println(err)
		return
	}
	codec, err := keysetCodec()
	if err != nil {
		fmt.Println(err)
		return
	}

	token := ""
	for {
		page, err := keysetOrders(ctx, connection, schema, codec, token)
		if err != nil {
			fmt.Println(err)
			return
		}
		for _, item := range page.Items {
			fmt.Println(item.ID)
		}
		if !page.Meta.HasNext {
			return
		}
		// Clients send this back as page[after]; it is opaque and tamper-proof.
		token = page.Meta.NextCursor
	}
}
