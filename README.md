# plan2md

**Combine a `.sql` query and SQL Server `.sqlplan` / `.xml` execution plan into one concise, offline tuning packet.**

![plan2md UI](screenshot-light.png)
![plan2md UI](screenshot-light_2.png)
![plan2md UI](screenshot-light_3.png)
![plan2md UI](screenshot-light_4.png)

## Why I Built This
Raw SQL Server execution plans are noisy XML files—often 200+ KB for a single query. Pasting raw XML straight into an LLM burns thousands of tokens, buries the actual bottleneck, and risks leaking proprietary database or schema names to external cloud services.

**plan2md** runs **100% locally** on your machine and converts execution plans into two clean formats:
- **Markdown (Human):** Ready to paste into Jira tickets, incident post-mortems, or team reviews.
- **YAML (LLM):** Stripped of XML noise (~90% size reduction) so local or approved LLMs can reason accurately over operators, row counts, and warnings.

## Key Features
- 🔒 **100% Offline & Local-Only:** Zero internet calls, zero telemetry—no query text or plan XML ever leaves your machine.
- 🛡️ **Automatic DB Name Redaction:** Scrubs database names locally before you share notes or prompts.
- ⚡ **~90% Bloat Reduction:** Compresses typical 200+ KB `.sqlplan` files down to ~20 KB (~5,000 tokens).
- 🔍 **Deterministic Local Diagnostics:** Automatically flags common bottlenecks before you read a single line of XML:
  - Blocking `Sort` / `TopN Sort` operators
  - `Nested Loops` row amplification / fan-out
  - Dynamic `ORDER BY` / unknown runtime parameter traps
  - Lazy `Table Spool` / `Index Spool` overhead
  - Outdated table statistics (`modification_counter` / low sampling ratios)
- 📄 **Flexible Input:** Drag-and-drop `.sql` and `.sqlplan`/`.xml` files (supports both Actual and Estimated plans in UTF-8 or SSMS default UTF-16).

## Quick Start
1. Download the latest `plan2md.exe` from the [**Releases**](https://github.com/sesioramadhan/plan2md/releases) page.
2. Export your Estimated or Actual Execution Plan from SSMS (`Save Execution Plan As...` → `.sqlplan`).
3. Drop your `.sql` and `.sqlplan` files into **plan2md** (or paste the text directly).
4. Toggle **Markdown (Human)** or **YAML (LLM)** and copy or download your tuning packet.

## Example Output (YAML Mode)
A 235 KB execution plan compressed down to 19.8 KB (~5,045 tokens):

```yaml
plan: {type: Estimated, sql_server: 15.0.4223.1, showplan: "1.539", stmts: 1, est_cost: 861.86, ctfp_mult: 17.2}
top_op: {op: "#3", phys: Sort, pct: 96, cost: 824.28, est: 10}
verdict: "Row amplification at #5: 74,690 -> 292,534 (3.9x) (Nested Loops) inflates the stream feeding #3 Sort (96% cost)."
findings:
  - {id: F1, sev: P1, op: "#3", operator: Sort (TopN Sort), pct: "96%", est: 10 rows}
  - {id: F2, sev: P1, op: "#5", operator: Nested Loops, est: "292,534 rows", mech: "Fan-out >= 3x"}
  - {id: F3, sev: P1, op: "#42", operator: Table Spool (Lazy Spool), pct: "1%", est: 2 rows}
