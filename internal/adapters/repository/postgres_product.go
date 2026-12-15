package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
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

	var productID string
	err = tx.QueryRow(ctx, selectExistingSQL, record.AccountID, record.ExternalSource, record.ExternalID).Scan(&productID)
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
			productID,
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
			return fmt.Errorf("update Product %s: %w", productID, err)
		}

	case errors.Is(err, pgx.ErrNoRows):
		productID = record.ID
		if productID == "" {
			productID, err = generateID()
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
			productID,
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

	if record.PropertyDetail != nil {
		if err = upsertPropertyDetail(ctx, tx, productID, record.AccountID, record.PropertyDetail); err != nil {
			return err
		}
	}
	if err = upsertPhotoUploads(ctx, tx, productID, record.AccountID, images); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func upsertPropertyDetail(
	ctx context.Context,
	tx pgx.Tx,
	productID string,
	accountID string,
	detail *domain.PropertyDetailRecord,
) error {
	payload := detail.Data

	// Preserve existing editorial history/legacy snapshots if the property was already managed.
	var existingHistoryJSON, existingLegacyJSON []byte
	err := tx.QueryRow(ctx,
		`SELECT data->'history', data->'legacy' FROM public."PropertyDetail" WHERE "productId" = $1`,
		productID,
	).Scan(&existingHistoryJSON, &existingLegacyJSON)
	if err == nil {
		if len(existingHistoryJSON) > 0 {
			var history []domain.PropertyDetailHistoryEntry
			if uErr := json.Unmarshal(existingHistoryJSON, &history); uErr == nil && history != nil {
				payload.History = history
			}
		}
		if len(existingLegacyJSON) > 0 {
			var legacy map[string]any
			if uErr := json.Unmarshal(existingLegacyJSON, &legacy); uErr == nil && legacy != nil {
				payload.Legacy = legacy
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("lookup PropertyDetail %s: %w", productID, err)
	}

	if payload.History == nil {
		payload.History = []domain.PropertyDetailHistoryEntry{}
	}
	if payload.Legacy == nil {
		payload.Legacy = map[string]any{}
	}

	detailJSON, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal PropertyDetail data: %w", err)
	}

	var creationKey *string
	if detail.CreationKey != "" {
		ck := detail.CreationKey
		creationKey = &ck
	}

	const upsertDetailSQL = `
		INSERT INTO public."PropertyDetail" ("productId", "accountId", data, "creationKey", "updatedAt")
		VALUES ($1, $2, $3::jsonb, $4, now())
		ON CONFLICT ("productId") DO UPDATE
		SET data = EXCLUDED.data,
		    "creationKey" = COALESCE(public."PropertyDetail"."creationKey", EXCLUDED."creationKey"),
		    "updatedAt" = now()`
	if _, err = tx.Exec(ctx, upsertDetailSQL, productID, accountID, detailJSON, creationKey); err != nil {
		return fmt.Errorf("upsert PropertyDetail %s: %w", productID, err)
	}
	return nil
}

func upsertPhotoUploads(ctx context.Context, tx pgx.Tx, productID, accountID string, images []string) error {
	if len(images) == 0 {
		return nil
	}
	const upsertPhotoSQL = `
		INSERT INTO public."PropertyPhotoUpload" ("productId", "accountId", "uploadId", url)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT ("productId", "uploadId") DO UPDATE
		SET url = EXCLUDED.url`

	for _, imgURL := range images {
		if imgURL == "" {
			continue
		}
		uploadID := buildPhotoUploadID(imgURL)
		if _, err := tx.Exec(ctx, upsertPhotoSQL, productID, accountID, uploadID, imgURL); err != nil {
			return fmt.Errorf("upsert PropertyPhotoUpload %s/%s: %w", productID, uploadID, err)
		}
	}
	return nil
}

func buildPhotoUploadID(imgURL string) string {
	sum := sha256.Sum256([]byte(imgURL))
	return "scrappy-" + hex.EncodeToString(sum[:12])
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
