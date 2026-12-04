package commerce

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/754studio/consultant-v2/internal/checkout"
)

type Repository struct {
	DB *sql.DB
}

func NewRepository(db *sql.DB) *Repository { return &Repository{DB: db} }

func (r *Repository) SearchProducts(ctx context.Context, workspaceID, siteID, query, category string, maxPriceKopeks int64, inStockOnly bool) ([]Product, error) {
	var b strings.Builder
	args := []any{workspaceID, siteID}
	b.WriteString(`
		SELECT id::text, workspace_id::text, site_id::text, sku, title, description, category,
		       price_kopeks, stock, vat_code
		FROM products
		WHERE workspace_id = $1::uuid AND site_id = $2::uuid`)
	n := 3
	if strings.TrimSpace(query) != "" {
		b.WriteString(fmt.Sprintf(` AND (title ILIKE $%d OR description ILIKE $%d OR sku ILIKE $%d OR category ILIKE $%d)`, n, n, n, n))
		args = append(args, "%"+strings.TrimSpace(query)+"%")
		n++
	}
	if strings.TrimSpace(category) != "" {
		b.WriteString(fmt.Sprintf(` AND category ILIKE $%d`, n))
		args = append(args, strings.TrimSpace(category))
		n++
	}
	if maxPriceKopeks > 0 {
		b.WriteString(fmt.Sprintf(` AND price_kopeks <= $%d`, n))
		args = append(args, maxPriceKopeks)
		n++
	}
	if inStockOnly {
		b.WriteString(` AND stock > 0`)
	}
	b.WriteString(` ORDER BY title ASC LIMIT 20`)
	rows, err := r.DB.QueryContext(ctx, b.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Product
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.SiteID, &p.SKU, &p.Title, &p.Description, &p.Category, &p.PriceKopeks, &p.Stock, &p.VATCode); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) GetProduct(ctx context.Context, workspaceID, siteID, productID string) (Product, error) {
	var p Product
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, sku, title, description, category,
		       price_kopeks, stock, vat_code
		FROM products
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND site_id = $3::uuid`,
		productID, workspaceID, siteID,
	).Scan(&p.ID, &p.WorkspaceID, &p.SiteID, &p.SKU, &p.Title, &p.Description, &p.Category, &p.PriceKopeks, &p.Stock, &p.VATCode)
	return p, err
}

func (r *Repository) ListProducts(ctx context.Context, workspaceID, siteID string) ([]Product, error) {
	return r.SearchProducts(ctx, workspaceID, siteID, "", "", 0, false)
}

func (r *Repository) UpsertCartLine(ctx context.Context, workspaceID, siteID, threadID, productID string, qty int) error {
	_, err := r.DB.ExecContext(ctx, `
		INSERT INTO session_carts (thread_id, workspace_id, site_id, product_id, quantity, updated_at)
		VALUES ($1, $2::uuid, $3::uuid, $4::uuid, $5, now())
		ON CONFLICT (thread_id, product_id) DO UPDATE
		SET quantity = EXCLUDED.quantity, updated_at = now()`,
		threadID, workspaceID, siteID, productID, qty)
	return err
}

func (r *Repository) RemoveCartLine(ctx context.Context, threadID, productID string) error {
	_, err := r.DB.ExecContext(ctx, `
		DELETE FROM session_carts WHERE thread_id = $1 AND product_id = $2::uuid`, threadID, productID)
	return err
}

func (r *Repository) GetCart(ctx context.Context, workspaceID, siteID, threadID string) (Cart, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT p.id::text, p.workspace_id::text, p.site_id::text, p.sku, p.title, p.description, p.category,
		       p.price_kopeks, p.stock, p.vat_code, c.quantity
		FROM session_carts c
		JOIN products p ON p.id = c.product_id
		WHERE c.thread_id = $1 AND c.workspace_id = $2::uuid AND c.site_id = $3::uuid
		ORDER BY p.title`, threadID, workspaceID, siteID)
	if err != nil {
		return Cart{}, err
	}
	defer rows.Close()
	cart := Cart{ThreadID: threadID}
	for rows.Next() {
		var p Product
		var qty int
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.SiteID, &p.SKU, &p.Title, &p.Description, &p.Category, &p.PriceKopeks, &p.Stock, &p.VATCode, &qty); err != nil {
			return Cart{}, err
		}
		line := CartLine{Product: p, Quantity: qty, LineKopeks: p.PriceKopeks * int64(qty)}
		cart.Lines = append(cart.Lines, line)
		cart.TotalKopeks += line.LineKopeks
	}
	return cart, rows.Err()
}

func (r *Repository) FindPendingOrder(ctx context.Context, threadID, idempotenceKey string) (Order, bool, error) {
	var o Order
	var items []byte
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, thread_id, customer_contact, items_json,
		       total_kopeks, status, COALESCE(external_payment_id, ''), COALESCE(payment_url, ''), idempotence_key
		FROM orders WHERE thread_id = $1 AND idempotence_key = $2 AND status = 'pending'`,
		threadID, idempotenceKey,
	).Scan(&o.ID, &o.WorkspaceID, &o.SiteID, &o.ThreadID, &o.CustomerContact, &items, &o.TotalKopeks, &o.Status, &o.ExternalPaymentID, &o.PaymentURL, &o.IdempotenceKey)
	if err == sql.ErrNoRows {
		return Order{}, false, nil
	}
	if err != nil {
		return Order{}, false, err
	}
	_ = json.Unmarshal(items, &o.Items)
	return o, true, nil
}

func (r *Repository) InsertOrder(ctx context.Context, o Order) (Order, error) {
	items, err := json.Marshal(o.Items)
	if err != nil {
		return Order{}, err
	}
	err = r.DB.QueryRowContext(ctx, `
		INSERT INTO orders (
			workspace_id, site_id, thread_id, customer_contact, items_json, total_kopeks,
			status, external_payment_id, payment_url, idempotence_key
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5::jsonb, $6, $7, NULLIF($8, ''), NULLIF($9, ''), $10
		) RETURNING id::text`,
		o.WorkspaceID, o.SiteID, o.ThreadID, o.CustomerContact, string(items), o.TotalKopeks,
		o.Status, o.ExternalPaymentID, o.PaymentURL, o.IdempotenceKey,
	).Scan(&o.ID)
	return o, err
}

func (r *Repository) UpdateOrderPayment(ctx context.Context, orderID, externalID, payURL, status string) error {
	_, err := r.DB.ExecContext(ctx, `
		UPDATE orders SET external_payment_id = $2, payment_url = $3, status = $4, updated_at = now()
		WHERE id = $1::uuid`, orderID, externalID, payURL, status)
	return err
}

func (r *Repository) GetOrder(ctx context.Context, workspaceID, siteID, orderID string) (Order, error) {
	var o Order
	var items []byte
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, thread_id, customer_contact, items_json,
		       total_kopeks, status, COALESCE(external_payment_id, ''), COALESCE(payment_url, ''), idempotence_key
		FROM orders
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND site_id = $3::uuid`,
		orderID, workspaceID, siteID,
	).Scan(&o.ID, &o.WorkspaceID, &o.SiteID, &o.ThreadID, &o.CustomerContact, &items, &o.TotalKopeks, &o.Status, &o.ExternalPaymentID, &o.PaymentURL, &o.IdempotenceKey)
	if err != nil {
		return Order{}, err
	}
	_ = json.Unmarshal(items, &o.Items)
	return o, nil
}

func (r *Repository) GetOrderByExternal(ctx context.Context, externalID string) (Order, error) {
	var o Order
	var items []byte
	err := r.DB.QueryRowContext(ctx, `
		SELECT id::text, workspace_id::text, site_id::text, thread_id, customer_contact, items_json,
		       total_kopeks, status, COALESCE(external_payment_id, ''), COALESCE(payment_url, ''), idempotence_key
		FROM orders WHERE external_payment_id = $1`, externalID,
	).Scan(&o.ID, &o.WorkspaceID, &o.SiteID, &o.ThreadID, &o.CustomerContact, &items, &o.TotalKopeks, &o.Status, &o.ExternalPaymentID, &o.PaymentURL, &o.IdempotenceKey)
	if err != nil {
		return Order{}, err
	}
	_ = json.Unmarshal(items, &o.Items)
	return o, nil
}

func (r *Repository) SeedProduct(ctx context.Context, p Product) error {
	_, err := r.DB.ExecContext(ctx, `
		INSERT INTO products (workspace_id, site_id, sku, title, description, category, price_kopeks, stock, vat_code)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (site_id, sku) DO UPDATE SET
			title = EXCLUDED.title, description = EXCLUDED.description, category = EXCLUDED.category,
			price_kopeks = EXCLUDED.price_kopeks, stock = EXCLUDED.stock, vat_code = EXCLUDED.vat_code,
			updated_at = now()`,
		p.WorkspaceID, p.SiteID, p.SKU, p.Title, p.Description, p.Category, p.PriceKopeks, p.Stock, p.VATCode)
	return err
}

// Ensure checkout.OrderItem usable after unmarshal
var _ = checkout.OrderItem{}
