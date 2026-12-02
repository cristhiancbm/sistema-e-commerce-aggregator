-- Ajuste de compatibilidad: convertir stock textual a numérico para soportar operaciones transaccionales.
-- Se respeta el nombre de columna "stock" en la tabla productos.
ALTER TABLE productos ADD COLUMN stock_num INT NOT NULL DEFAULT 0;
UPDATE productos SET stock_num = COALESCE(CAST(REGEXP_SUBSTR(stock, '[0-9]+') AS UNSIGNED), 0);
ALTER TABLE productos DROP COLUMN stock;
ALTER TABLE productos CHANGE COLUMN stock_num stock INT NOT NULL DEFAULT 0;

-- Tabla de órdenes de compra.
CREATE TABLE IF NOT EXISTS ordenes (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  usuario_id BIGINT NOT NULL,
  total DECIMAL(10,2) NOT NULL,
  estado VARCHAR(30) NOT NULL DEFAULT 'COMPLETADA',
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT fk_ordenes_usuario FOREIGN KEY (usuario_id) REFERENCES usuarios(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Detalle de ítems por orden.
CREATE TABLE IF NOT EXISTS orden_items (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  orden_id BIGINT NOT NULL,
  producto_id BIGINT UNSIGNED NOT NULL,
  cantidad INT NOT NULL,
  precio_unitario DECIMAL(10,2) NOT NULL,
  subtotal DECIMAL(10,2) NOT NULL,
  CONSTRAINT fk_orden_items_orden FOREIGN KEY (orden_id) REFERENCES ordenes(id) ON DELETE CASCADE,
  CONSTRAINT fk_orden_items_producto FOREIGN KEY (producto_id) REFERENCES productos(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
