#!/usr/bin/env python3
"""Generates api/openapi.json, api/postman/* and api/bruno/* from one step list, so the three never drift.

Steps run in order as an end-to-end flow against a seeded database (see docs/API.md, "Koleksi API").
Body values written as "#name#" become the unquoted variable {{name}} (numbers, arrays)."""
import json
import os
import re
import shutil

ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "api")
ADMIN, USER = "token", "userToken"

S = []  # (folder, name, method, path, query, auth, body, status, code, saves, schema)


def step(folder, name, method, path, status, code="SUCCESS", query=None, auth=ADMIN, body=None, saves=None, schema=None):
    S.append(dict(folder=folder, name=name, method=method, path=path, query=query or {}, auth=auth, body=body,
                  status=status, code=code, saves=saves or {}, schema=schema))


# saves: variable -> JS expression over `body` (the parsed response)
step("Health", "Liveness", "GET", "/healthz", 200, auth=None)
step("Health", "Readiness", "GET", "/readyz", 200, auth=None)

A = "/api/auth/v1"
step("Auth", "Login admin", "POST", A + "/login", 200, auth=None, schema="LoginRequest",
     body={"email": "{{adminEmail}}", "password": "{{adminPassword}}"}, saves={"token": "body.data.access_token"})
step("Auth", "Login wrong password", "POST", A + "/login", 401, "INVALID_CREDENTIALS", auth=None, schema="LoginRequest",
     body={"email": "{{adminEmail}}", "password": "wrong-password"})
step("Auth", "Register", "POST", A + "/register", 201, auth=None, schema="RegisterRequest",
     body={"name": "Demo User {{runId}}", "email": "user{{runId}}@example.test", "password": "Demo-Pass#{{runId}}"},
     saves={"newUserId": "body.data.id"})
step("Auth", "Register duplicate email", "POST", A + "/register", 409, "EMAIL_TAKEN", auth=None, schema="RegisterRequest",
     body={"name": "Demo User", "email": "user{{runId}}@example.test", "password": "Demo-Pass#{{runId}}"})
step("Auth", "Login new user", "POST", A + "/login", 200, auth=None, schema="LoginRequest",
     body={"email": "user{{runId}}@example.test", "password": "Demo-Pass#{{runId}}"}, saves={"userToken": "body.data.access_token"})
step("Auth", "Me", "GET", A + "/me", 200)
step("Auth", "Me without token", "GET", A + "/me", 401, "UNAUTHORIZED", auth=None)

C = "/api/master/v1/categories"
step("Categories", "Create category", "POST", C, 201, schema="CategoryRequest",
     body={"name": "Kategori {{runId}}", "description": "Dibuat oleh koleksi API"}, saves={"categoryId": "body.data.id"})
step("Categories", "List categories", "GET", C, 200, query={"search": "Kategori", "sort_by": "name", "sort_order": "asc", "page": "1", "limit": "10"})
step("Categories", "List categories invalid sort", "GET", C, 400, "INVALID_QUERY_PARAMETER", query={"sort_by": "password_hash"})
step("Categories", "Get category", "GET", C + "/{{categoryId}}", 200)
step("Categories", "Update category", "PUT", C + "/{{categoryId}}", 200, schema="CategoryRequest",
     body={"name": "Kategori {{runId}} (ubah)", "description": "Diubah oleh koleksi API"})

P = "/api/master/v1/products"
product = {"sku": "SKU-{{runId}}", "name": "Produk {{runId}}", "description": "Produk demo",
           "category_id": "#categoryId#", "price": 150000, "is_active": True}
step("Products", "Create product", "POST", P, 201, schema="ProductRequest", body=product, saves={"productId": "body.data.id"})
step("Products", "Create product duplicate SKU", "POST", P, 409, "SKU_TAKEN", schema="ProductRequest", body=product)
step("Products", "List products", "GET", P, 200, query={"search": "SKU-{{runId}}", "category_id": "{{categoryId}}", "is_active": "true", "min_price": "0", "sort_by": "price", "sort_order": "desc"})
step("Products", "Get product", "GET", P + "/{{productId}}", 200)
step("Products", "Get product not found", "GET", P + "/999999999", 404, "PRODUCT_NOT_FOUND")
step("Products", "Update product", "PUT", P + "/{{productId}}", 200, schema="ProductRequest", body={**product, "price": 175000})

CU = "/api/master/v1/customers"
customer = {"name": "Pelanggan {{runId}}", "email": "cust{{runId}}@example.test", "phone": "081234567890", "address": "Jl. Contoh No. 3", "is_active": True}
step("Customers", "Create customer", "POST", CU, 201, schema="CustomerRequest", body=customer, saves={"customerId": "body.data.id"})
step("Customers", "List customers", "GET", CU, 200, query={"search": "Pelanggan {{runId}}", "is_active": "true", "sort_by": "name"})
step("Customers", "Get customer", "GET", CU + "/{{customerId}}", 200)
step("Customers", "Update customer", "PUT", CU + "/{{customerId}}", 200, schema="CustomerRequest", body={**customer, "address": "Jl. Contoh No. 4"})

I = "/api/inventory/v1"
step("Inventory", "Stock in", "POST", I + "/products/{{productId}}/stock-in", 201, schema="StockInRequest", body={"quantity": 10, "reason": "Barang masuk dari supplier"})
step("Inventory", "Stock out", "POST", I + "/products/{{productId}}/stock-out", 201, schema="StockOutRequest", body={"quantity": 1, "reason": "Barang rusak"})
step("Inventory", "Stock out insufficient", "POST", I + "/products/{{productId}}/stock-out", 409, "INSUFFICIENT_STOCK", schema="StockOutRequest", body={"quantity": 1000000, "reason": "Melebihi stok"})
step("Inventory", "Adjustment", "POST", I + "/products/{{productId}}/adjustments", 201, schema="AdjustmentRequest", body={"counted_stock": 20, "reason": "Stock opname"})
step("Inventory", "Product stock movements", "GET", I + "/products/{{productId}}/stock-movements", 200, query={"sort_by": "created_at", "sort_order": "asc"})
step("Inventory", "All stock movements", "GET", I + "/stock-movements", 200, query={"type": "stock_in", "date_from": "2026-01-01", "limit": "20"})

O = "/api/sales/v1/orders"
order = {"customer_id": "#customerId#", "notes": "Pesanan demo", "items": [{"product_id": "#productId#", "quantity": 2}]}
step("Orders", "Create order", "POST", O, 201, schema="CreateOrderRequest", body=order, saves={"orderId": "body.data.id"})
step("Orders", "List orders", "GET", O, 200, query={"status": "confirmed", "customer_id": "{{customerId}}", "sort_by": "ordered_at", "sort_order": "desc"})
step("Orders", "Get order", "GET", O + "/{{orderId}}", 200)
step("Orders", "Complete order", "POST", O + "/{{orderId}}/complete", 200)
step("Orders", "Cancel completed order", "POST", O + "/{{orderId}}/cancel", 409, "INVALID_ORDER_STATE", schema="CancelOrderRequest", body={"reason": "Terlambat"})
step("Orders", "Create second order", "POST", O, 201, schema="CreateOrderRequest", body=order, saves={"orderId2": "body.data.id"})
step("Orders", "Cancel order", "POST", O + "/{{orderId2}}/cancel", 200, schema="CancelOrderRequest", body={"reason": "Pelanggan membatalkan"})

U = "/api/users/v1"
step("Users", "Get profile", "GET", U + "/profile", 200)
step("Users", "Update profile", "PUT", U + "/profile", 200, schema="UpdateProfileRequest", body={"name": "Admin Demo", "email": "{{adminEmail}}"})
step("Users", "Change password (new user)", "PUT", U + "/profile/password", 200, auth=USER, schema="ChangePasswordRequest",
     body={"current_password": "Demo-Pass#{{runId}}", "new_password": "Demo-Pass#{{runId}}-new"})
step("Users", "Old token after password change", "GET", U + "/profile", 401, "SESSION_REVOKED", auth=USER)
step("Users", "List users", "GET", U + "/users", 200, query={"search": "user{{runId}}", "role": "viewer", "is_active": "true", "sort_by": "email"})
step("Users", "Get user", "GET", U + "/users/{{newUserId}}", 200)
step("Users", "Replace user roles", "PUT", U + "/users/{{newUserId}}/roles", 200, schema="ReplaceRolesRequest", body={"role_codes": ["warehouse"]})
step("Users", "Deactivate user", "PATCH", U + "/users/{{newUserId}}/status", 200, schema="SetStatusRequest", body={"is_active": False})
step("Users", "List roles", "GET", U + "/roles", 200,
     saves={"viewerRoleId": "body.data.find(r => r.code === 'viewer').id",
            "viewerPermissions": "JSON.stringify(body.data.find(r => r.code === 'viewer').permissions)"})
# Writes the viewer role's current permissions back unchanged: shows the endpoint without altering access.
step("Users", "Replace role permissions (unchanged)", "PUT", U + "/roles/{{viewerRoleId}}/permissions", 200,
     schema="ReplacePermissionsRequest", body={"permission_codes": "#viewerPermissions#"})

step("Delete", "Delete customer with orders", "DELETE", CU + "/{{customerId}}", 409, "CUSTOMER_HAS_ORDERS")
step("Delete", "Delete product with history", "DELETE", P + "/{{productId}}", 409, "PRODUCT_IN_USE")
step("Delete", "Delete category with products", "DELETE", C + "/{{categoryId}}", 409, "CATEGORY_IN_USE")
step("Delete", "Create unused category", "POST", C, 201, schema="CategoryRequest", body={"name": "Sementara {{runId}}"}, saves={"tempCategoryId": "body.data.id"})
step("Delete", "Delete unused category", "DELETE", C + "/{{tempCategoryId}}", 200)

step("Logout", "Logout", "POST", A + "/logout", 200)
step("Logout", "Me after logout", "GET", A + "/me", 401, "SESSION_REVOKED")

# ---------- request schemas (mirror the binding tags in app/features/*/dto) ----------
def obj(required, **props):
    return {"type": "object", "additionalProperties": False, "required": required, "properties": props}


STR = lambda mx=None, **kw: {"type": "string", **({"maxLength": mx} if mx else {}), **kw}
INT = lambda **kw: {"type": "integer", "format": "int64", **kw}
SCHEMAS = {
    "RegisterRequest": obj(["name", "email", "password"], name=STR(100), email=STR(254, format="email"), password=STR(72, minLength=8)),
    "LoginRequest": obj(["email", "password"], email=STR(254), password=STR()),
    "CategoryRequest": obj(["name"], name=STR(100), description=STR(1000)),
    "ProductRequest": obj(["sku", "name", "category_id", "price"], sku=STR(pattern="^[A-Z0-9][A-Z0-9-]{2,31}$"), name=STR(150),
                          description=STR(2000), category_id=INT(minimum=1), price=INT(minimum=0, description="Rupiah"),
                          is_active={"type": "boolean", "default": True}),
    "CustomerRequest": obj(["name"], name=STR(150), email=STR(254, format="email"), phone=STR(pattern="^\\+?[0-9]{8,19}$"),
                           address=STR(1000), is_active={"type": "boolean", "default": True}),
    "StockInRequest": obj(["quantity"], quantity=INT(minimum=1, maximum=1000000), reason=STR(500)),
    "StockOutRequest": obj(["quantity", "reason"], quantity=INT(minimum=1, maximum=1000000), reason=STR(500)),
    "AdjustmentRequest": obj(["counted_stock", "reason"], counted_stock=INT(minimum=0, maximum=2147483647), reason=STR(500)),
    "CreateOrderRequest": obj(["customer_id", "items"], customer_id=INT(minimum=1), notes=STR(1000),
                              items={"type": "array", "minItems": 1, "maxItems": 50, "description": "product_id must be unique",
                                     "items": obj(["product_id", "quantity"], product_id=INT(minimum=1), quantity=INT(minimum=1, maximum=1000))}),
    "CancelOrderRequest": obj(["reason"], reason=STR(500)),
    "UpdateProfileRequest": obj(["name", "email"], name=STR(100), email=STR(254, format="email")),
    "ChangePasswordRequest": obj(["current_password", "new_password"], current_password=STR(), new_password=STR(72, minLength=8)),
    "SetStatusRequest": obj(["is_active"], is_active={"type": "boolean"}),
    "ReplaceRolesRequest": obj(["role_codes"], role_codes={"type": "array", "minItems": 1, "maxItems": 10, "items": STR(50)}),
    "ReplacePermissionsRequest": obj(["permission_codes"], permission_codes={"type": "array", "maxItems": 100, "items": STR(100)}),
}

PERMISSION = {  # (method, openapi path prefix) -> required permission; mirrors app/route/*.go
    ("GET", C): "category.read", ("POST", C): "category.write", ("PUT", C): "category.write", ("DELETE", C): "category.write",
    ("GET", P): "product.read", ("POST", P): "product.write", ("PUT", P): "product.write", ("DELETE", P): "product.write",
    ("GET", CU): "customer.read", ("POST", CU): "customer.write", ("PUT", CU): "customer.write", ("DELETE", CU): "customer.delete",
    ("POST", I): "inventory.adjust", ("GET", I): "inventory.read",
    ("POST", O): "order.create", ("GET", O): "order.read",
    ("GET", U + "/users"): "user.read", ("PATCH", U + "/users"): "user.manage", ("PUT", U + "/users"): "user.manage",
    ("GET", U + "/roles"): "role.read", ("PUT", U + "/roles"): "role.manage",
}


def oapi_path(path):
    return re.sub(r"\{\{\w+\}\}|/999999999", "/{id}", path).replace("//", "/").replace("/{id}/{id}", "/{id}")


def permission(method, path):
    if path.endswith("/complete"):
        return "order.complete"
    if path.endswith("/cancel"):
        return "order.cancel"
    best = max((p for (m, p) in PERMISSION if m == method and path.startswith(p)), key=len, default=None)
    return PERMISSION.get((method, best))


def body_text(body):
    return re.sub(r'"#(\w+)#"', r"{{\1}}", json.dumps(body, indent=2, ensure_ascii=False))


def openapi():
    paths = {}
    for s in S:
        p = oapi_path(s["path"])
        op = paths.setdefault(p, {}).setdefault(s["method"].lower(), {"tags": [s["folder"] if s["folder"] != "Delete" else s["path"].split("/")[4].capitalize()],
                                                                       "summary": s["name"], "responses": {}})
        if s["auth"]:
            op["security"] = [{"bearerAuth": []}]
            perm = permission(s["method"], p)
            op["description"] = f"Requires permission `{perm}`." if perm else "Requires a valid session."
            for st, ref in (("401", "Error"), ("503", "Error")) + ((("403", "Error"),) if perm else ()):
                op["responses"].setdefault(st, {"$ref": f"#/components/responses/{ref}"})
        if "{id}" in p:
            op["parameters"] = [{"name": "id", "in": "path", "required": True, "schema": INT(minimum=1)}]
        for k in s["query"]:
            op.setdefault("parameters", [])
            if all(x["name"] != k for x in op["parameters"]):
                op["parameters"].append({"name": k, "in": "query", "required": False, "schema": {"type": "string"}})
        if s["schema"]:
            op["requestBody"] = {"required": True, "content": {"application/json": {"schema": {"$ref": f"#/components/schemas/{s['schema']}"}}}}
            op["responses"].setdefault("400", {"$ref": "#/components/responses/Error"})
        st = str(s["status"])
        if s["status"] < 300:
            op["responses"][st] = {"$ref": "#/components/responses/Success"}
        else:
            r = op["responses"].get(st)
            codes = (r or {}).get("x-error-codes", []) if r and "$ref" not in r else []
            op["responses"][st] = {"description": "Error", "x-error-codes": sorted(set(codes + [s["code"]])),
                                   "content": {"application/json": {"schema": {"$ref": "#/components/schemas/Envelope"}}}}
    for p in paths.values():
        for op in p.values():
            op["responses"] = dict(sorted(op["responses"].items()))
    return {
        "openapi": "3.0.3",
        "info": {"title": "Inventory & Sales Order API", "version": "1.0.0",
                 "description": "Generated by scripts/gen-api.py. Every response uses the envelope described in docs/API.md."},
        "servers": [{"url": "http://localhost:8090"}],
        "paths": paths,
        "components": {
            "securitySchemes": {"bearerAuth": {"type": "http", "scheme": "bearer", "bearerFormat": "JWT"}},
            "schemas": {**SCHEMAS, "Envelope": {"type": "object", "properties": {
                "meta": {"type": "object", "properties": {
                    "log_code": STR(), "code": STR(), "title": STR(), "message": STR(), "time": STR(),
                    "error": {"type": "object", "properties": {"code": STR(), "details": {"type": "array", "items": {"type": "object"}}}}}},
                "data": {}}}},
            "responses": {"Success": {"description": "Success (meta.code = SUCCESS)", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/Envelope"}}}},
                          "Error": {"description": "Error (see meta.error.code)", "content": {"application/json": {"schema": {"$ref": "#/components/schemas/Envelope"}}}}},
        },
    }


def js_checks(s, api):
    lines = [f"{'pm.test' if api == 'pm' else 'test'}('status {s['status']} {s['code']}', function () {{",
             f"  {'pm.response.to.have.status' if api == 'pm' else 'expect(res.getStatus()).to.equal'}({s['status']});",
             f"  {'var body = pm.response.json();' if api == 'pm' else 'var body = res.getBody();'}",
             f"  {'pm.expect' if api == 'pm' else 'expect'}(body.meta.code).to.equal('{s['code']}');",
             "});"]
    if s["saves"]:
        lines.append("var body = " + ("pm.response.json();" if api == "pm" else "res.getBody();"))
        for var, expr in s["saves"].items():
            lines.append(f"{'pm.collectionVariables.set' if api == 'pm' else 'bru.setVar'}('{var}', {expr});")
    return lines


def postman():
    folders = {}
    for s in S:
        url = "{{baseUrl}}" + s["path"]
        query = [{"key": k, "value": v} for k, v in s["query"].items()]
        raw = url + ("?" + "&".join(f"{k}={v}" for k, v in s["query"].items()) if query else "")
        req = {"method": s["method"], "header": [], "url": {"raw": raw, "host": ["{{baseUrl}}"],
                                                          "path": [x for x in s["path"].split("/") if x], **({"query": query} if query else {})}}
        if s["auth"]:
            req["auth"] = {"type": "bearer", "bearer": [{"key": "token", "value": "{{" + s["auth"] + "}}", "type": "string"}]}
        else:
            req["auth"] = {"type": "noauth"}
        if s["body"] is not None:
            req["header"].append({"key": "Content-Type", "value": "application/json"})
            req["body"] = {"mode": "raw", "raw": body_text(s["body"])}
        item = {"name": s["name"], "request": req, "event": [{"listen": "test", "script": {"type": "text/javascript", "exec": js_checks(s, "pm")}}]}
        folders.setdefault(s["folder"], []).append(item)
    first = folders["Health"][0]
    first["event"].append({"listen": "prerequest", "script": {"type": "text/javascript", "exec": ["pm.collectionVariables.set('runId', Date.now());"]}})
    return {"info": {"name": "Inventory & Sales Order API", "description": "Generated by scripts/gen-api.py. Run in order (end-to-end flow).",
                     "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
            "item": [{"name": f, "item": items} for f, items in folders.items()],
            "variable": [{"key": k, "value": ""} for k in ["runId", "token", "userToken", "newUserId", "categoryId", "productId", "customerId",
                                                          "orderId", "orderId2", "viewerRoleId", "viewerPermissions", "tempCategoryId"]]}


def postman_env(name, url):
    return {"name": name, "values": [{"key": "baseUrl", "value": url, "enabled": True},
                                     {"key": "adminEmail", "value": "admin@inventory.test", "enabled": True},
                                     {"key": "adminPassword", "value": "", "enabled": True, "type": "secret"}]}


def bruno():
    out = {"bruno.json": json.dumps({"version": "1", "name": "Inventory & Sales Order API", "type": "collection",
                                     "ignore": ["node_modules", ".git"]}, indent=2) + "\n"}
    for name, url in (("local", "http://localhost:8090"), ("e2e", "http://127.0.0.1:8091")):
        out[f"environments/{name}.bru"] = ("vars {\n  baseUrl: " + url + "\n  adminEmail: admin@inventory.test\n}\n"
                                           "vars:secret [\n  adminPassword\n]\n")
    folder_seq = {}
    for seq, s in enumerate(S, 1):
        folder = f"{list(dict.fromkeys(x['folder'] for x in S)).index(s['folder']) + 1:02d}-{s['folder']}"
        folder_seq[folder] = folder_seq.get(folder, 0) + 1
        q = "&".join(f"{k}={v}" for k, v in s["query"].items())
        m = s["method"].lower()
        body_mode = "json" if s["body"] is not None else "none"
        auth_mode = "bearer" if s["auth"] else "none"
        parts = [f"meta {{\n  name: {s['name']}\n  type: http\n  seq: {seq}\n}}\n",
                 f"{m} {{\n  url: {{{{baseUrl}}}}{s['path']}{'?' + q if q else ''}\n  body: {body_mode}\n  auth: {auth_mode}\n}}\n"]
        if s["query"]:
            parts.append("params:query {\n" + "".join(f"  {k}: {v}\n" for k, v in s["query"].items()) + "}\n")
        if s["auth"]:
            parts.append(f"auth:bearer {{\n  token: {{{{{s['auth']}}}}}\n}}\n")
        if s["body"] is not None:
            parts.append("body:json {\n" + "".join("  " + l + "\n" for l in body_text(s["body"]).splitlines()) + "}\n")
        if seq == 1:
            parts.append("script:pre-request {\n  bru.setVar('runId', Date.now());\n}\n")
        lines = js_checks(s, "test")
        parts.append("tests {\n" + "".join("  " + l + "\n" for l in lines) + "}\n")
        fname = re.sub(r"[^A-Za-z0-9]+", "-", s["name"]).strip("-").lower()
        out[f"{folder}/{folder_seq[folder]:02d}-{fname}.bru"] = "\n".join(parts)
    return out


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)


if __name__ == "__main__":
    shutil.rmtree(os.path.join(ROOT, "bruno"), ignore_errors=True)
    write(os.path.join(ROOT, "openapi.json"), json.dumps(openapi(), indent=2, ensure_ascii=False) + "\n")
    write(os.path.join(ROOT, "postman", "collection.json"), json.dumps(postman(), indent=2, ensure_ascii=False) + "\n")
    for n, u in (("local", "http://localhost:8090"), ("e2e", "http://127.0.0.1:8091")):
        write(os.path.join(ROOT, "postman", f"{n}.environment.json"), json.dumps(postman_env(n, u), indent=2) + "\n")
    for rel, text in bruno().items():
        write(os.path.join(ROOT, "bruno", rel), text)
    print(f"{len(S)} requests, {sum(len(v) for v in openapi()['paths'].values())} OpenAPI operations")
