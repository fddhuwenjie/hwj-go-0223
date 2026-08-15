# HTTP JSON 接口

- `POST /projects`：创建项目，请求字段为 `project_id`、`target_cents` 和 RFC3339 格式的 `deadline`。
- `GET /projects/{id}`：读取项目、当前承诺和结算结果。
- `POST /projects/{id}/pledges`：使用 `user_id`、`request_id`、`delta_cents` 增减承诺，同一请求重复提交保持幂等。
- `POST /projects/{id}/withdrawals`：使用 `user_id` 和 `request_id` 撤回当前承诺。
- `POST /projects/{id}/settlement`：使用 `request_id` 在截止后结算，多次或并发调用返回同一最终结果。

接口拒绝未知 JSON 字段和多余尾部内容。金额统一使用分表示，避免浮点误差。业务冲突返回 HTTP 409，输入错误返回 HTTP 400，不存在的项目返回 HTTP 404。
