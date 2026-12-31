//go:build integration

package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"order-processing-system/internal/model"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func connectDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=orders port=5432 sslmode=disable TimeZone=UTC"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Skipf("skipping integration test: cannot connect to postgres: %v", err)
	}
	require.NoError(t, db.AutoMigrate(&model.Order{}, &model.OrderItem{}))
	return db
}

// txRepo wraps a repository in a transaction that is rolled back after each
// test, keeping the DB clean between runs.
func txRepo(t *testing.T, db *gorm.DB) (*OrderRepository, func()) {
	t.Helper()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	return NewOrderRepository(tx), func() { tx.Rollback() }
}

func newOrder(customerID string) *model.Order {
	return &model.Order{
		CustomerID:  customerID,
		Status:      model.StatusPending,
		TotalAmount: 1000,
		Currency:    "USD",
		Items: []model.OrderItem{
			{ProductID: "p1", Quantity: 1, UnitPrice: 1000, Subtotal: 1000},
		},
	}
}

func TestIntegration_CreateAndGet(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	order := newOrder("customer-1")
	require.NoError(t, repo.Create(context.Background(), order))
	require.NotEqual(t, uuid.Nil, order.ID)

	got, err := repo.Get(context.Background(), order.ID)
	require.NoError(t, err)
	require.Equal(t, order.ID, got.ID)
	require.Equal(t, "customer-1", got.CustomerID)
	require.Equal(t, model.StatusPending, got.Status)
	require.Len(t, got.Items, 1)
}

func TestIntegration_GetNotFound(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	_, err := repo.Get(context.Background(), uuid.New())
	require.ErrorIs(t, err, ErrNotFound)
}

func TestIntegration_List(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	require.NoError(t, repo.Create(context.Background(), newOrder("c1")))
	require.NoError(t, repo.Create(context.Background(), newOrder("c2")))

	orders, total, err := repo.List(context.Background(), nil, 10, 0)
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(2))
	require.GreaterOrEqual(t, len(orders), 2)
}

func TestIntegration_ListFilterByStatus(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	require.NoError(t, repo.Create(context.Background(), newOrder("c1")))

	status := model.StatusPending
	orders, total, err := repo.List(context.Background(), &status, 10, 0)
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(1))
	for _, o := range orders {
		require.Equal(t, model.StatusPending, o.Status)
	}
}

func TestIntegration_Cancel(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	order := newOrder("c1")
	require.NoError(t, repo.Create(context.Background(), order))

	got, err := repo.Cancel(context.Background(), order.ID)
	require.NoError(t, err)
	require.Equal(t, model.StatusCancelled, got.Status)
}

func TestIntegration_CancelNonPendingFails(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	order := newOrder("c1")
	require.NoError(t, repo.Create(context.Background(), order))

	// Move to PROCESSING first
	_, err := repo.UpdateStatus(context.Background(), order.ID, model.StatusProcessing)
	require.NoError(t, err)

	_, err = repo.Cancel(context.Background(), order.ID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "only PENDING")
}

func TestIntegration_UpdateStatus(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	order := newOrder("c1")
	require.NoError(t, repo.Create(context.Background(), order))

	got, err := repo.UpdateStatus(context.Background(), order.ID, model.StatusProcessing)
	require.NoError(t, err)
	require.Equal(t, model.StatusProcessing, got.Status)
}

func TestIntegration_UpdateStatusInvalidTransitionFails(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	order := newOrder("c1")
	require.NoError(t, repo.Create(context.Background(), order))

	// PENDING → SHIPPED is not a valid transition
	_, err := repo.UpdateStatus(context.Background(), order.ID, model.StatusShipped)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid status transition")
}

func TestIntegration_ProcessPending(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	require.NoError(t, repo.Create(context.Background(), newOrder("c1")))
	require.NoError(t, repo.Create(context.Background(), newOrder("c2")))

	count, err := repo.ProcessPending(context.Background(), time.Now().UTC())
	require.NoError(t, err)
	require.GreaterOrEqual(t, count, int64(2))
}

func TestIntegration_ProcessPendingSkipsNonPending(t *testing.T) {
	db := connectDB(t)
	repo, rollback := txRepo(t, db)
	defer rollback()

	order := newOrder("c1")
	require.NoError(t, repo.Create(context.Background(), order))
	_, err := repo.UpdateStatus(context.Background(), order.ID, model.StatusProcessing)
	require.NoError(t, err)

	count, err := repo.ProcessPending(context.Background(), time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, int64(0), count)
}
