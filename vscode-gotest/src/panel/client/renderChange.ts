// The Change tab's markup, from the host's model: pure strings, embedded in
// the webview by source (see helpers.ts).
import type {
  ChangeBehaviorView,
  ChangeTab,
  DecisionView,
  Mark,
} from "../protocol.js";
import type { Helpers } from "./helpers.js";

export type ChangeRender = ReturnType<typeof renderChange>;

export interface ChangeUi {
  allDecisions: boolean;
  showAccepted: boolean;
  review: Record<string, boolean>;
  open: Record<string, boolean>;
  rows: Record<string, ChangeBehaviorView[]>;
  // The document's other lists on show, by title.
  lists: Record<string, boolean>;
}

export function renderChange(h: Helpers) {
  const { esc, button, slot, ibtn, fold } = h;

  const mark = (m: Mark | undefined): string =>
    m
      ? ` <span class="mark t-${m.tone}" title="${esc(m.detail)}">${esc(m.text)}</span>`
      : "";

  const decision = (d: DecisionView): string => {
    const k = { key: d.key, scope: "change" };
    const open =
      d.open === "diff"
        ? button("Diff", "openDiff", k)
        : d.open === "source"
          ? button("Open", "openSource", k)
          : "";
    return `<div class="decision${d.accepted ? " accepted" : ""}">
<span class="kind t-${d.tone}">${esc(d.kind)}</span>
<span class="what">${esc(d.what)}${mark(d.mark)}</span>
<span class="fact mono t-${d.tone}">${esc(d.fact)}</span>
<span class="where mono dim">${esc(d.where).replace(/\//g, "/<wbr>")}</span>
<span class="d-acts">${open}${button(d.accepted ? "Reopen" : "Accept", "accept", k, "btn small", ` aria-pressed="${d.accepted}"`)}</span>
</div>`;
  };

  // behavior is a row under its package, as the Now list draws a row: its
  // actions the list's icons, at its right.
  const behavior = (r: ChangeBehaviorView): string => {
    const k = { key: r.key, scope: "change" };
    return `<div class="ti k-leaf lv-2"><div class="tr static">${slot()}<span class="sign c-${esc(r.change)}" aria-hidden="true">${esc(r.sign)}</span><span class="sr">${esc(r.change)}</span><span class="lbl"><span class="dim">${esc(r.suite)} ›</span> ${esc(r.text)}${mark(r.mark)} <span class="mono dim">${esc(r.where)}</span></span><span class="grow"></span><span class="ractions kb">${r.canRun ? ibtn("run", `Run ${r.text}`, "run", k) : ""}${r.canOpen ? ibtn("source", `Open the source of ${r.text}`, "openSource", k) : ""}</span></div></div>`;
  };

  const context = (m: ChangeTab): string => {
    const head = m.head
      ? `<span class="mono strong">${esc(m.head)}</span>`
      : "";
    const base = `<span class="dim">compared with</span> ${button(m.base ?? "choose a base…", "chooseBase", { scope: "change" }, "base-btn mono", m.canChooseBase ? ` aria-label="Base: ${esc(m.base ?? "none")}. Choose another"` : " disabled")}`;
    const ev = m.evidence;
    const evidence = ev
      ? `<div class="dim">${esc(ev.text)}${ev.action ? " " + button(ev.action.label, ev.action.act, { scope: "change" }) : ""}${ev.picks
          .map(
            (p) =>
              ` <span class="pick${p.missing ? " t-warn" : ""}"${p.missing ? ` data-tip="This run's saved results were deleted, so it is not used"` : ""}>${esc(p.label)}${button("×", "dropEvidence", { key: p.id, scope: "change" }, "act", ` aria-label="Stop using ${esc(p.label)} as evidence"`)}</span>`,
          )
          .join("")}</div>`
      : "";
    const busy =
      m.busy === "run"
        ? `<div class="live-line" role="status"><span class="dot" aria-hidden="true"></span>Testing this change… ${button("Stop", "cancel", { scope: "change" }, "btn small danger")}</div>`
        : m.busy
          ? `<div class="dim" role="status">Comparing…</div>`
          : "";
    return `<div class="ctx-top">${head}${base}${h.picker(m.folders, "change")}${m.exit ? `<span class="t-warn">${esc(m.exit)}</span>` : ""}</div>${evidence}${busy}`;
  };

  const review = (r: NonNullable<ChangeTab["review"]>): string => {
    const scope = "change";
    const artifact = r.artifact
      ? `<span class="${r.artifact.missing ? "t-warn" : "dim"}">${esc(r.artifact.name)}${r.artifact.missing ? " (missing)" : ""}</span> ${button("Remove base run", "clearArtifact", { scope })}`
      : button("Choose base run…", "chooseArtifact", { scope });
    const discovery =
      r.discovery === undefined || r.artifact
        ? ""
        : button(
            r.discovery
              ? "Disable automatic baseline"
              : "Use automatic baseline",
            "toggleDiscovery",
            { scope },
          );
    const revision =
      r.baseline && !r.baseline.reason
        ? `<span class="pick mono" title="${esc(r.baseline.commit)}">${r.baseline.origin === "local" ? "Local" : "File"} · ${esc(r.baseline.commit.slice(0, 12))}</span>`
        : "";
    const links = r.links.map(
      (link) =>
        `<div>${esc(link.label)} ${link.canOpen ? button(link.diff ? "Diff" : "Open scenario", link.diff ? "openDiff" : "openSource", { scope, key: link.key }) : ""}</div>`,
    );
    return `<section class="notice suite-review" aria-label="Suite review">
<div class="dim">${esc(r.checks)}</div>
<div>${esc(r.changes)}</div>
<div>${esc(r.evidence)}</div>
<p><strong>Next</strong> ${esc(r.next)}</p>
${r.rerun ? `<div><code>${esc(r.rerun)}</code> ${r.canRun ? button("Rerun", "run", { scope, key: "review" }) : ""}</div>` : ""}
${links.slice(0, 3).join("")}
${links.length > 3 ? `<details><summary>${links.length - 3} more links</summary>${links.slice(3).join("")}</details>` : ""}
<p>${revision} ${button("Full audit", "fullAudit", { scope })} ${artifact} ${discovery}</p>
</section>`;
  };

  const body = (m: ChangeTab, ui: ChangeUi): string => {
    if (m.empty) return h.empty(m.empty, "change");
    const parts: string[] = [];
    if (m.notice)
      parts.push(`<div class="notice" role="status">${esc(m.notice)}</div>`);
    if (m.error) {
      parts.push(
        `<div class="notice warn" role="alert">The comparison failed.<pre class="row-out">${esc(m.error)}</pre></div>`,
      );
      return parts.join("");
    }
    parts.push(
      `<div class="headline"><h1>${esc(m.headline ?? "")}</h1><p class="dim">${esc(m.sub ?? "")}</p></div>`,
    );
    if (m.review) parts.push(review(m.review));
    const shown = ui.allDecisions ? m.decisions : m.decisions.slice(0, m.shown);
    if (shown.length > 0)
      parts.push(
        `<div class="decisions">${shown.map(decision).join("")}</div>`,
      );
    if (m.moreText && !ui.allDecisions)
      parts.push(
        fold(
          m.moreText,
          "allDecisions",
          false,
          {},
          `Show all ${m.decisions.length}`,
        ),
      );
    if (m.accepted.length > 0)
      parts.push(
        `${fold(`${m.accepted.length} accepted`, "showAccepted", ui.showAccepted)}${
          ui.showAccepted
            ? `<div class="decisions">${m.accepted.map(decision).join("")}</div>`
            : ""
        }`,
      );
    if (m.routine.length > 0)
      parts.push(
        `${h.section("Routine, accept as a group")}<div class="list">${m.routine
          .map((g) => {
            const all = g.accepted === g.count;
            const review = !!ui.review[g.id];
            return `<div class="group-row"><span><strong>${g.count.toLocaleString("en-US")}</strong> ${esc(g.what)}${g.accepted > 0 && !all ? ` <span class="dim">· ${g.accepted} accepted</span>` : ""}${all ? ` <span class="t-pass">· accepted</span>` : ""}</span>${button(review ? "Hide" : "Review", "review", { group: g.id }, "link", ` aria-expanded="${review}"`)}${button(all ? "Reopen all" : "Accept all", "acceptAll", { key: g.id, scope: "change" }, "btn small")}</div>${
              review
                ? `<div class="decisions inset">${g.rows.map(decision).join("")}</div>`
                : ""
            }`;
          })
          .join("")}</div>`,
      );
    if (m.lines) {
      const l = m.lines;
      const open = (
        key: string,
        text: string,
        ok: boolean,
        cls = "link mono",
      ) =>
        ok
          ? button(text, "openSource", { key, scope: "change" }, cls)
          : `<span class="mono">${esc(text)}</span>`;
      const rows = l.files.map(
        (f) =>
          `<div class="line-row"><span class="mono">${esc(f.file)}</span><span class="ranges">${f.ranges
            .slice(0, 6)
            .map((r) => open(r.key, r.text, f.canOpen, "link mono warn-link"))
            .join(
              ", ",
            )}${f.ranges.length > 6 ? ` <span class="dim">+${f.ranges.length - 6} more</span>` : ""}</span>${f.canOpen ? button("Open", "openSource", { key: f.key, scope: "change" }) : ""}</div>`,
      );
      if (l.noCoverage)
        rows.push(
          `<div class="line-row note"><span class="dim">${esc(l.noCoverage)}</span>${button("Test this change", "auditRun", { scope: "change" })}</div>`,
        );
      if (l.note)
        rows.push(
          `<div class="line-row note"><span class="dim">${esc(l.note)}</span>${l.head ? "" : button("Test this change", "auditRun", { scope: "change" })}</div>`,
        );
      parts.push(
        `<div class="section-head">${h.section("Changed lines no test ran")}${l.head ? `<span class="t-warn">${esc(l.head)}</span>` : ""}</div><div class="list">${rows.join("")}</div><p class="dim footnote">Per-file percentages and line gutters stay in VS Code's Test Coverage view.</p>`,
      );
    }
    if (m.packages.length > 0)
      parts.push(
        `${h.section("Behaviors by package")}<div class="list tree">${m.packages
          .map((p) => {
            const open = !!ui.open[p.pkg];
            const rows = ui.rows[p.pkg];
            return `<div class="ti k-pkg pin lv-1${open ? " is-open" : ""}"><button type="button" class="tr" data-act="changePackage" data-pkg="${esc(p.pkg)}" aria-expanded="${open}">${slot(open)}<span class="lbl mono">${esc(p.name)}</span><span class="grow"></span><span class="counts dim">${esc(p.delta)}</span></button>${
              open
                ? `<div class="tg">${rows ? rows.map(behavior).join("") : `<div class="ti-note lv-2 dim">Loading…</div>`}</div>`
                : ""
            }</div>`;
          })
          .join("")}</div>`,
      );
    for (const l of m.lists)
      parts.push(
        `${fold(`${l.title} · ${l.items.length}`, "changeList", !!ui.lists[l.title], { list: l.title })}${
          ui.lists[l.title]
            ? `<ul class="plain">${l.items.map((i) => `<li>${esc(i)}</li>`).join("")}</ul>`
            : ""
        }`,
      );
    parts.push(
      `<p class="dim footnote">Accepting is a note in this workspace only. It resets when the head commit changes.</p>`,
    );
    return parts.join("");
  };

  return { context, body, decision, behavior };
}
