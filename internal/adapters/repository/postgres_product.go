package repository

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

// PostgresProductRepository persists ProductRecord values into public."Product".
type PostgresProductRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresProductRepository constructs a repository backed by a pgx connection pool.
func NewPostgresProductRepository(pool *pgxpool.Pool) *PostgresProductRepository {
	return &PostgresProductRepository{pool: pool}
}

// UpsertProduct inserts or updates a row in public."Product" matched by accountId, externalSource, and externalId.
func (r *PostgresProductRepository) UpsertProduct(ctx context.Context, record domain.ProductRecord) error {
	if record.AccountID == "" {
		return fmt.Errorf("%w: accountId is required", domain.ErrInvalidInput)
	}
	if record.ExternalID == "" || record.ExternalSource == "" {
		return fmt.Errorf("%w: externalId and externalSource are required", domain.ErrInvalidInput)
	}

	metaJSON, err := json.Marshal(record.Metadata)
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	images := record.Images
	if images == nil {
		images = []string{}
	}

	now := time.Now().UTC()
	syncedAt := record.LastSyncedAt
	if syncedAt.IsZero() {
		syncedAt = now
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// Schema has btree indexes on externalId/externalSource without a UNIQUE constraint,
	// so we perform a transactional lookup-then-update/insert to preserve idempotency.
	const selectExistingSQL = `
		SELECT id
		FROM public."Product"
		WHERE "accountId" = $1
		  AND "externalSource" = $2
		  AND "externalId" = $3
		  AND "isDelete" = false
		LIMIT 1
		FOR UPDATE`

	var existingID string
	err = tx.QueryRow(ctx, selectExistingSQL, record.AccountID, record.ExternalSource, record.ExternalID).Scan(&existingID)
	switch {
	case err == nil:
		const updateSQL = `
			UPDATE public."Product"
			SET name = $2,
			    description = $3,
			    price = $4,
			    "categoryId" = $5,
			    "assignedToId" = $6,
			    sku = $7,
			    stock = $8,
			    currency = $9,
			    metadata = $10::jsonb,
			    images = $11,
			    "isActive" = $12,
			    "lastSyncedAt" = $13,
			    "updatedAt" = $14
			WHERE id = $1`
		if _, err = tx.Exec(ctx, updateSQL,
			existingID,
			record.Name,
			record.Description,
			record.Price,
			record.CategoryID,
			record.AssignedToID,
			record.SKU,
			record.Stock,
			record.Currency,
			metaJSON,
			images,
			record.IsActive,
			syncedAt,
			now,
		); err != nil {
			return fmt.Errorf("update Product %s: %w", existingID, err)
		}

	case errors.Is(err, pgx.ErrNoRows):
		newID := record.ID
		if newID == "" {
			newID, err = generateID()
			if err != nil {
				return fmt.Errorf("generate product id: %w", err)
			}
		}
		const insertSQL = `
			INSERT INTO public."Product" (
				id, "accountId", name, description, price, "categoryId", "assignedToId",
				sku, stock, currency, metadata, images, "isActive", "isDelete",
				"externalId", "externalSource", "lastSyncedAt", "createdAt", "updatedAt"
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7,
				$8, $9, $10, $11::jsonb, $12, $13, $14,
				$15, $16, $17, $18, $19
			)`
		if _, err = tx.Exec(ctx, insertSQL,
			newID,
			record.AccountID,
			record.Name,
			record.Description,
			record.Price,
			record.CategoryID,
			record.AssignedToID,
			record.SKU,
			record.Stock,
			record.Currency,
			metaJSON,
			images,
			record.IsActive,
			record.IsDelete,
			record.ExternalID,
			record.ExternalSource,
			syncedAt,
			now,
			now,
		); err != nil {
			return fmt.Errorf("insert Product: %w", err)
		}

	default:
		return fmt.Errorf("lookup existing Product: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func generateID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	), nil
}
