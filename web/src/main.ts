// Lattice web UI: one list box per field, coloured by value state.
// Charts, tables, search and bookmarks are tasks LT-701..LT-717.

type State = "selected" | "possible" | "alternative" | "excluded" | "selected-excluded";

interface ValueState {
  text: string;
  state: State;
}

interface FieldState {
  name: string;
  distinct: number;
  selected: boolean;
  values: ValueState[];
}

interface FieldsResponse {
  fields?: FieldState[];
  error?: string;
}

interface Op {
  op: string;
  field?: string;
  values?: string[];
}

const fieldsEl = document.getElementById("fields") as HTMLElement;
const messageEl = document.getElementById("message") as HTMLElement;
const selectionsEl = document.getElementById("selections") as HTMLElement;
const clearAllEl = document.getElementById("clear-all") as HTMLButtonElement;

function showMessage(text: string): void {
  messageEl.textContent = text;
  messageEl.hidden = text === "";
}

async function call(path: string, op?: Op): Promise<void> {
  try {
    const res = await fetch(path, op
      ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(op) }
      : undefined);
    const body = (await res.json()) as FieldsResponse;
    if (!res.ok || !body.fields) {
      showMessage(body.error ?? `Request failed with status ${res.status}`);
      return;
    }
    showMessage("");
    render(body.fields);
  } catch (err) {
    showMessage(`Cannot reach the server: ${String(err)}`);
  }
}

function render(fields: FieldState[]): void {
  fieldsEl.replaceChildren(...fields.map(listBox));
  const chips = fields
    .filter((f) => f.selected)
    .map((f) => {
      const chip = document.createElement("span");
      chip.className = "chip";
      const picked = f.values.filter((v) => v.state === "selected" || v.state === "selected-excluded");
      chip.textContent = `${f.name}: ${picked.map((v) => v.text).join(", ")}`;
      return chip;
    });
  selectionsEl.replaceChildren(...chips);
}

function listBox(f: FieldState): HTMLElement {
  const box = document.createElement("section");
  box.className = "listbox";
  const title = document.createElement("h2");
  title.textContent = f.name;
  const count = document.createElement("small");
  count.textContent = String(f.distinct);
  title.append(count);
  const list = document.createElement("ul");
  for (const v of f.values) {
    const item = document.createElement("li");
    item.className = v.state;
    item.textContent = v.text === "" ? "(empty)" : v.text;
    item.title = `${v.text}: ${v.state}`;
    item.addEventListener("click", (ev) => {
      const toggle = ev.ctrlKey || ev.metaKey;
      void call("/api/select", { op: toggle ? "toggle" : "select", field: f.name, values: [v.text] });
    });
    list.append(item);
  }
  if (f.distinct > f.values.length) {
    const more = document.createElement("li");
    more.className = "more";
    more.textContent = `${f.distinct - f.values.length} more values`;
    list.append(more);
  }
  box.append(title, list);
  return box;
}

clearAllEl.addEventListener("click", () => void call("/api/select", { op: "clear-all" }));
void call("/api/fields");
