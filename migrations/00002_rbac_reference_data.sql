-- Reference data the application code depends on (permission codes are checked by route middleware).
-- This is not development seed data: it is required in every environment.

-- +goose Up
INSERT INTO permissions (code, description) VALUES
    ('user.read',        'View users and their roles'),
    ('user.manage',      'Create, disable users and assign roles'),
    ('role.read',        'View roles and permissions'),
    ('role.manage',      'Change role permissions'),
    ('category.read',    'View categories'),
    ('category.write',   'Create, update, delete categories'),
    ('product.read',     'View products'),
    ('product.write',    'Create, update, delete products'),
    ('customer.read',    'View customers'),
    ('customer.write',   'Create and update customers'),
    ('customer.delete',  'Delete customers'),
    ('inventory.read',   'View stock movements'),
    ('inventory.adjust', 'Stock in, stock out and adjustments'),
    ('order.read',       'View sales orders'),
    ('order.create',     'Create sales orders'),
    ('order.complete',   'Mark sales orders as completed'),
    ('order.cancel',     'Cancel sales orders and restore stock');

INSERT INTO roles (code, name, description, is_default) VALUES
    ('admin',     'Administrator',  'Full access including user and role management', FALSE),
    ('sales',     'Sales Staff',    'Manages customers and sales orders',              FALSE),
    ('warehouse', 'Warehouse Staff','Manages catalog and stock',                       FALSE),
    ('viewer',    'Viewer',         'Read-only catalog access; default for public registration', TRUE);

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
JOIN permissions p ON
    r.code = 'admin'
    OR (r.code = 'sales' AND p.code IN (
        'category.read', 'product.read', 'customer.read', 'customer.write',
        'inventory.read', 'order.read', 'order.create', 'order.complete'))
    OR (r.code = 'warehouse' AND p.code IN (
        'category.read', 'category.write', 'product.read', 'product.write',
        'inventory.read', 'inventory.adjust', 'order.read'))
    OR (r.code = 'viewer' AND p.code IN ('category.read', 'product.read'));

-- +goose Down
DELETE FROM role_permissions;
DELETE FROM roles WHERE code IN ('admin', 'sales', 'warehouse', 'viewer');
DELETE FROM permissions;
