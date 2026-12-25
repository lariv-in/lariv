# `lariv.addresses_script_env`

`lariv.addresses_script_env` (`v0.0.1`, fingerprint `69c9ee77-a796-4869-961d-b4c8900c39aa`) registers address CRUD bindings (with human-in-the-loop `delete_address`) and read-only pin code lookup bindings in `lariv.script_env`.

## Bindings

### Contextual (`lariv.*`)

| Binding | Signature | Notes |
| :--- | :--- | :--- |
| `lariv.create_address` | `create_address({ label, line_1, line_2?, landmark?, city?, pincode }) -> int` | Requires `label`, `line_1`, and an existing `pincode`. Returns new address ID. |
| `lariv.update_address` | `update_address({ id, label, line_1, line_2?, landmark?, city?, pincode }) -> int` | Full replace. Requires positive `id`, `label`, `line_1`, and an existing `pincode`. |
| `lariv.get_address` | `get_address({ id }) -> { id, label, line_1, line_2, landmark, city, pincode, office_name, district, state_name }` | Requires positive `id`. |
| `lariv.list_addresses` | `list_addresses({ query?, sort?, page?, page_size? }) -> { results, total, page, page_size }` | Supports Lucene queries (e.g. `pincode:504273`, `pin_code.district:mumbai`). `page_size` defaults to 25 (max 100). |
| `lariv.get_pin_code` | `get_pin_code({ pincode }) -> { id, pincode, office_name, office_type, delivery, district, state_name, circle_name, region_name, division_name, latitude, longitude }` | Read-only lookup. |
| `lariv.list_pin_codes` | `list_pin_codes({ query?, sort?, page?, page_size? }) -> { results, total, page, page_size }` | Read-only search. Supports Lucene queries (e.g. `pincode:504273`, `district:mumbai`). `page_size` defaults to 25 (max 100). |

### Human-in-the-Loop (HITL)

| Binding | Signature | Notes |
| :--- | :--- | :--- |
| `delete_address` | `delete_address({ id }) -> { deleted, id }` | Requires human approval; preview fetches address details via `addresses.services.get_address`. |

Pin codes are intentionally read-only: no create, update, delete, or import bindings are exposed.
