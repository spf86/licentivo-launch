# Administrator AI workspace

Launch includes an administrator-only AI assistant, a persistent task center,
read-only scheduled checks, model configuration, MCP access and a separate AI operation log.
These are independent of **AI assisted integration**, which continues to build
local SDK integration prompts without calling a model service.

## Start using it

1. Sign in as a store administrator. Operations, support and customer accounts
   cannot discover or call the AI APIs.
2. Open **AI task center → AI model configuration** and add an enabled chat
   service. Supply its API key; leave the default model blank to discover its
   model catalog, or enter the exact model identifier when discovery is unavailable.
3. Open **AI assistant**, create a conversation and describe the desired work.
   Choose Excel, Word or PPT to request a downloadable file explicitly.
4. Open **Review and confirm** on a proposed system change. Check the stored
   current data and exact proposed arguments before confirming execution.
5. Follow progress in the original conversation or **AI task list**. The
   independent **AI operation log** shows actors, times, tool calls, approvals,
   cancellations and execution outcomes, with search, date/type/result filters
   and pagination.

The chat toolbar separates the service account from its model catalog. Multiple
accounts at the same vendor remain separate. Use **Refresh models** on a service
card to update its catalog. Model settings open in a right drawer. Both the `/`
storefront entry and `/admin` entry load the AI stylesheet.

Conversation menus support renaming and archiving. Archiving hides the conversation,
pauses its schedules, stops its chat work and revokes its MCP connection when present.
Task details and operation records retain the execution evidence.

## Long-term memory

Open **AI assistant → 长期记忆** to search, add, edit or forget preferences and
project facts. Each administrator has a separate encrypted collection of up to
100 topics. Cross-conversation recall and automatic extraction are enabled by
default. Turn off extraction for manual control, or turn off recall to pause
both features while keeping saved items available to manage.

In an ordinary chat, send `记住：报表格式=Excel` to save a preference or
`忘记报表格式` to forget that topic. Send the command on its own without files.
Launch handles these commands locally and excludes them from future model
history. They remain visible in the original conversation.

After a successful interactive turn, phrases suggesting a lasting preference
can trigger an additional billable request to the selected chat model. The
extractor receives only qualifying text typed in this turn, including recent
follow-ups. It has no tools. Launch checks that proposed values occur in the
source, filters common sensitive patterns and saves at most three facts per
turn. Avoid entering secrets. Extraction can miss or misclassify a preference.
Use the manager to review it or include `不要记住` in a message to skip extraction.

For each eligible chat step, Launch selects up to six items locally using
topic, word overlap and recency, then sends them to the selected model as
reference material. Mark an item for all conversations to make it generally
applicable. The current request takes precedence. Scheduled checks and MCP
requests do not use this collection. A clear correction can update an inferred
value. Other changes to an existing value suspend recall for that topic until
you keep the original, accept the proposal or edit the item.

Inferred items expire 180 days after extraction or correction. Saving an
inferred item explicitly with the same value makes it permanent. New manual
entries default to indefinite retention. The editor offers a choice of expiry dates.
Expired items immediately stop appearing in recall and the AI worker removes
them from storage. Forgetting or clearing stops future recall and blocks older
tasks from writing the data back. It leaves existing chat and task history,
backups and requests already sent to a provider intact.

The administrator API exposes `GET /api/v1/admin/ai/memories` and
`POST /api/v1/admin/ai/memories`. A mutation requires the last read `revision`
and an `action` of `save`, `forget`, `clear`, `keep`, `accept` or `settings`.
Reload after a stale revision response (HTTP 409) before choosing again.

## Automatic context compaction

The assistant checks the estimated input size before each model step, including
the system instructions, approved plan, current attachments, tool definitions
and results. It uses the selected model's catalog window when available, with a
32,768-token default and a local cap of 131,072. It starts summarizing older
messages near 75% of this window or when more than 64 unsummarized conversation
messages accumulate. Image and text costs are estimates.

The selected chat model merges older records with the previous summary. This
can add billable model requests. Long histories are processed in batches.
Summary requests have no tools. They exclude the current prompt, attachment
bytes and private reasoning. The chat displays **已自动压缩上下文** when finished.
Original messages remain in the database. The encrypted conversation summary
is scoped to its owner and conversation and can be rebuilt after a restore.
Separate task summaries stay in the encrypted checkpoint.

The assistant keeps the current request, the latest additional instruction
and the latest approval receipt intact. Tool calls and their results stay
together. Summaries are reference material only. The server still checks
permissions, approvals and completed plan steps independently. Oversized
records may be excerpted. If summarization fails, the assistant uses excerpts
and recent messages without advancing the saved conversation summary.

When a provider explicitly rejects an overlong input, Launch retries the chat
step once if it can make the request smaller. This does not replay tools.
Timeouts, rate limits and truncated output do not trigger this retry. If the
current request alone is too large, reduce the attachments or use a model
with a larger window.

## Uploads and planning

The attachment button accepts up to four files per message, 8 MB each: UTF-8,
UTF-16 or GBK text/CSV, Markdown/JSON/log/XML/YAML, `.docx`, `.xlsx`, `.pptx`,
text PDFs and PNG/JPEG/WebP images. Text extraction is bounded to 120 KB per file;
PDFs are limited to 100 pages and bounded decompression/structure/read budgets.
Scanned PDFs require an image or text export. Images are sent using the native
multimodal protocol and require a model with vision support.

Uploads and extracted text are vault-encrypted and owned by the administrator.
They expire after 24 hours; expired files are cleaned by the AI worker. The active
upload allowance is 64 MB / 100 files per administrator. Attachment IDs cannot be
used by another administrator or bound to another conversation. Select **继续使用** on an
available attachment in the same conversation to include its contents in a new message.
Expired attachments retain their filenames in conversation history.

**Plan task** lets AI query first and propose up to 64 steps. Review the plan
before execution. Its executor uses the approved tools and change actions.
The worker saves encrypted checkpoints, waits for approval receipts and passes
actual results, including newly created record IDs, to dependent steps.
Use **从已保存步骤继续** after a model interruption or a 64-round pause.

Open **本次自动审批** before sending a request to authorize specific operations
for that request and its confirmed plan. The choices cover new product drafts,
document drafts and SEO settings. The grant expires after 24 hours.
**关闭本次自动审批** returns queued automatic changes to manual review. Refunds,
staff changes, publishing and paid images require individual approval.

The assistant can look up all 31 admin routes. For steps requiring credentials
or a local file, open the linked admin page from the conversation. Complete the
operation there, then return to the card and report completion. The worker
receives that acknowledgment and can query the business record to verify it.

While a chat task is running, **Send additional requirements** adds instructions
to its next model step. A draft with attachments stays in the composer until the
current task finishes or the administrator removes the attachments. **Stop** cancels a queued chat or interrupts an active
model request and stops subsequent steps. Existing results and proposals remain.
Committed business operations and already-submitted media are not rolled back.

Each administrator owns their conversations, tasks and generated files. Other
administrators can inspect the instance-wide AI operation log, but cannot open
someone else's conversation/files or approve their tasks. Downloads recheck
administrator authentication and ownership, including previews of generated files.

## Provider protocols

| Provider | Protocol | Capability |
| --- | --- | --- |
| OpenAI | Chat Completions / Images | Chat and image generation |
| DeepSeek | OpenAI compatible | Chat and tool calls |
| Anthropic Claude | Messages | Chat and tool calls |
| Alibaba Cloud Qwen | OpenAI compatible | Chat and tool calls |
| Alibaba Cloud Qwen-Image | DashScope image generation | Text to image |
| Zhipu GLM / Moonshot Kimi | OpenAI compatible | Chat and tool calls |
| Custom public HTTPS endpoint | OpenAI compatible | Chat or image generation |

Chat and image models have separate configurations. Several configurations can
use the same provider. A chat model can propose a task for a configured image
model. The administrator supplies model identifiers, region or workspace endpoints,
permissions and provider credits. Each preset is editable. Tool support depends
on the selected model.

Follow-up messages that omit the model reuse the conversation's last selection
when it is available on the selected service. Otherwise they use that service's
default model.

DashScope images use `/services/aigc/image-generation/generation` with
`input.messages` (the Qwen-Image generation API).

Protocol references: [Chat Completions](https://developers.openai.com/api/reference/resources/chat/methods/create),
[Images](https://developers.openai.com/api/reference/resources/images/methods/generate),
[Claude Messages](https://platform.claude.com/docs/en/api/messages),
[DeepSeek tools](https://api-docs.deepseek.com/api/create-chat-completion/),
[Qwen images](https://www.alibabacloud.com/help/en/model-studio/qwen-image-generation-and-editing-api-reference).

## Management tools

Queries use the same business services as the administration pages: catalog,
sales analytics, customers and their purchases, orders, refunds, invoices,
license synchronization, readiness, connection status, email configuration and
budgets, expiry reminders, policies, SEO, documentation, staff, translations and
audit records. Credentials/password hashes are never part of these views.

Sales queries accept a plan ID and an IANA time zone, such as
`America/New_York`, to match the filters in Sales Analytics. AI queries default
to `Asia/Shanghai` when the time zone is omitted. The `sales_transactions` query
takes the same filters and requires a currency. It supports pagination and an
optional `payment`, `refund` or `reversal` event type.

The `generate_sales_report` tool writes the Sales Analytics query, summary,
prior-period comparison and daily ledger totals to an Excel workbook. The first
sheet records the effective time zone, currency, environment and product/plan
filters. Amounts use the currency’s minor unit. Integers longer than 15 digits
are exported as text to preserve their exact value in Excel.

The model can propose changes for brand/product content, plan versions and
publishing/rollback/archive, default product, product documentation, SEO,
policies, customer/staff status and staff roles, entitlement holds, order
reconciliation, refund approval, invoice decisions, mail budgets, expiry
reminders, failed mail retries, authorization/security notification retries and
content translation. These proposals use typed, allowlisted service inputs.
The existing business validation, permission checks, audit and transaction rules
still apply. Pending proposals expire after 24 hours. Execution checks the current
data against the preview and refuses a stale proposal.

Product creation uses `save_product` with an empty ID and defaults to draft in
the model's management instructions. `create_document` creates a group when
needed, creates the article and saves its complete Markdown body in one confirmed
transaction. Publishing is explicit. It uses the editor's versioned document
commands; any failure rolls back the group and article together. Existing
documents can also be edited, moved, published or unpublished with their current
library version.

Passwords, payment/AI/licensing credentials, TLS private keys and backup restore
are maintained through their existing management screens. There is no arbitrary
HTTP, shell, SQL or executable-code tool exposed to a model.

## Generated files and tasks

- Excel produces `.xlsx`, with 1–5 sheets, up to 30 columns and 1,000 rows per
  sheet. Cells retain text/number/boolean types. Text starting with `=` remains
  text and cannot become a spreadsheet formula.
- Word produces `.docx` with an editable title and up to 50 sections.
- PowerPoint produces editable 16:9 `.pptx` slides, up to 30 slides with concise
  bullet content. These built-in layouts are structured documents, not a full
  slide-design or arbitrary-code engine.
- Office files are generated in Go without requiring Python, Node, Microsoft
  Office or a model-side file-generation service on the deployed server.
- The image composer offers square (1024 × 1024), landscape (1536 × 1024) and
  portrait (1024 × 1536) sizes. An image-only installation can open a conversation
  directly in image mode. Generation requires confirmation. PNG, JPEG and WebP
  results up to 20 MB are stored locally and use authenticated preview and download routes. A
  transient failure reading an image URL allows one more download attempt.
- On upgrade or backup restore, legacy video configurations are disabled.
  Unsubmitted video tasks and pending plans that require video generation are
  cancelled. Tasks that may have reached a provider are marked for review, with the original provider task ID when available.
  Completed tasks and their previously stored files remain accessible.
- Scheduled checks support 15-minute to 30-day intervals, daily, weekly, monthly
  and one-time execution. Calendar schedules use an IANA time zone and local
  clock time; monthly dates absent from a month are skipped. They may only query and
  analyze: the server refuses mutations, file generation and media tools even if
  a model attempts them. Results are appended to the selected original chat.

Model keys and artifact bytes are vault-encrypted. Artifact bytes are stored under
`<upload_dir>/ai-artifacts`; include the upload directory alongside the database
backup and master key when moving an installation. Database snapshots contain AI
configuration/history/task metadata; they do not embed upload-directory files.
Restoring a snapshot cancels pending AI work and disables schedules so that old
approvals and paid generation requests cannot be replayed after recovery. MCP
tokens are revoked after a snapshot restore.

## MCP connections

**MCP access** creates revocable administrator-owned connections for external
clients. Choose read-only queries or queries plus change proposals, with a 1–365 day lifetime or a permanent token. An explicit `days: 0` sets no expiry and returns `expires_at: null`. Permanent tokens can be revoked and still count toward the active connection limit. The result screen shows the complete bearer token once. Select **Copy token** before closing it. Only its SHA-256 digest is
stored. The endpoint is `<public_url>/mcp`, with no additional port or model key
required for the connection itself.

The endpoint implements stateless Streamable HTTP, MCP 2025-06-18: `initialize`,
`ping`, `tools/list` and `tools/call`. It returns JSON responses, accepts
notifications with HTTP 202, and returns 405 for optional GET/SSE streams.
Clients use a pre-issued `Authorization: Bearer ...` header; OAuth and the legacy
HTTP+SSE transport are not implemented. See the official
[transport specification](https://modelcontextprotocol.io/specification/2025-06-18/basic/transports).

External tools expose `query_system`, `management_help`, scoped `propose_change`
and `get_task`. Proposals return to the administrator's task center and cannot be
confirmed through MCP. Tokens are rechecked against the owner's active account
and administrator role on every call. Revocation/expiry prevents queued changes
from executing; the worker checks again inside the change transaction. Browser
cookies are not accepted at this endpoint. Origin checks, payload bounds and
per-connection rate limits apply; tool calls enter the AI operation log.

API destinations require public HTTPS. Outgoing connections validate and pin
public DNS addresses at dial time and reject redirects. API keys are not sent to
provider-supplied media download URLs. Provider error bodies are never reflected
to the user or the model. Uploaded or stored text is data, not permission to
execute a business operation.

## Verification

`go test ./internal/ai ./internal/app ./internal/httpapi ./internal/storage` runs
unit tests; database cases require the appropriate isolated MySQL fixtures.
`scripts/test-mysql.ps1` provisions a disposable MySQL instance and requires
`TestAIAdminWorkflow` to pass. That workflow verifies administrator-only access,
cross-administrator isolation, vault encryption, all three Office formats,
idempotent chat/file submission, confirmation/stale-preview enforcement, product
and complete-document creation/rollback, scoped plan execution, model discovery,
steering, active request cancellation, MCP permission/revocation/expiry, confirmed
image downloads, legacy task retirement, attachment reuse, scheduled read-only restrictions, revoked administrator
access and searchable AI operation records.

`node --test scripts/ai-workspace.test.mjs` checks generated media link handling
and provider/capability separation. Live provider billing, model-specific quality,
regional endpoints and paid image generation require credentials and
deployment acceptance. Automated tests use deterministic provider fixtures.
