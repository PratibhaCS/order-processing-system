CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE TABLE IF NOT EXISTS orders (
 id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
 customer_id TEXT NOT NULL,
 status VARCHAR(20) NOT NULL CHECK (status IN ('PENDING','PROCESSING','SHIPPED','DELIVERED','CANCELLED')),
 total_amount BIGINT NOT NULL CHECK (total_amount >= 0),
 currency CHAR(3) NOT NULL DEFAULT 'USD',
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_orders_status ON orders(status);
CREATE INDEX IF NOT EXISTS idx_orders_customer_id ON orders(customer_id);
CREATE INDEX IF NOT EXISTS idx_orders_status_created ON orders(status, created_at DESC);
CREATE TABLE IF NOT EXISTS order_items (
 id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
 order_id UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
 product_id TEXT NOT NULL,
 quantity INTEGER NOT NULL CHECK (quantity > 0),
 unit_price BIGINT NOT NULL CHECK (unit_price > 0),
 subtotal BIGINT NOT NULL CHECK (subtotal >= 0)
);
CREATE INDEX IF NOT EXISTS idx_order_items_order_id ON order_items(order_id);
