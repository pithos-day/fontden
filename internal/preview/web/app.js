"use strict";

// 既定で有効になっている機能。チェックを外すと 0 を指定する。
const DEFAULT_ON = new Set([
  "abvm", "blwm", "calt", "ccmp", "clig", "curs", "dist", "kern", "liga",
  "locl", "mark", "mkmk", "rclt", "rlig",
]);

// 機能の説明（ツールチップ用）。
const FEATURE_NAMES = {
  aalt: "Access All Alternates", calt: "Contextual Alternates", case: "Case-Sensitive Forms",
  ccmp: "Glyph Composition", clig: "Contextual Ligatures", c2sc: "Caps to Small Caps",
  dlig: "Discretionary Ligatures", dnom: "Denominators", expt: "Expert Forms",
  frac: "Fractions", fwid: "Full Widths", halt: "Alternate Half Widths",
  hist: "Historical Forms", hwid: "Half Widths", jp78: "JIS78 Forms", jp83: "JIS83 Forms",
  jp90: "JIS90 Forms", jp04: "JIS2004 Forms", kern: "Kerning", liga: "Standard Ligatures",
  lnum: "Lining Figures", locl: "Localized Forms", mark: "Mark Positioning",
  mkmk: "Mark to Mark", nalt: "Alternate Annotation Forms", nlck: "NLC Kanji Forms",
  numr: "Numerators", onum: "Oldstyle Figures", ordn: "Ordinals", palt: "Proportional Alternate Widths",
  pkna: "Proportional Kana", pnum: "Proportional Figures", pwid: "Proportional Widths",
  ruby: "Ruby Notation Forms", salt: "Stylistic Alternates", sinf: "Scientific Inferiors",
  smcp: "Small Capitals", subs: "Subscript", sups: "Superscript", swsh: "Swash",
  titl: "Titling", tnum: "Tabular Figures", trad: "Traditional Forms", twid: "Third Widths",
  unic: "Unicase", vert: "Vertical Writing", vkna: "Vertical Kana", vpal: "Proportional Alternate Vertical Metrics",
  vrt2: "Vertical Alternates and Rotation", zero: "Slashed Zero",
};

const AXIS_NAMES = { wght: "Weight", wdth: "Width", ital: "Italic", slnt: "Slant", opsz: "Optical size" };

const PRESETS = [
  ["日本語", "あのイーハトーヴォのすきとおった風、夏でも底に冷たさをもつ青いそら。"],
  ["英字", "The quick brown fox jumps over the lazy dog."],
  ["数字", "0123456789 1/2 3/4 ¥1,234.50 +−×÷=%"],
  ["約物", "「かぎ括弧」『二重』（丸括弧）【隅付き】…—・、。！？"],
  ["かな", "あいうえお かきくけこ アイウエオ ｱｲｳｴｵ ゃゅょっ ャュョッ"],
  ["合字", "office fluffy ffi ffl -> => != <= >= === www"],
  ["全文字", "ABCDEFGHIJKLMNOPQRSTUVWXYZ\nabcdefghijklmnopqrstuvwxyz\n0123456789 !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"],
];

const $ = (sel) => document.querySelector(sel);
const STORE = "fontden-preview";

function load() {
  try {
    return JSON.parse(localStorage.getItem(STORE)) || {};
  } catch {
    return {};
  }
}

function save(state) {
  try {
    localStorage.setItem(STORE, JSON.stringify(state));
  } catch {
    // 保存できなくても動く。
  }
}

const saved = load();
const textEl = $("#text");
textEl.value = saved.text ?? PRESETS[0][1] + "\n" + PRESETS[1][1];

const cards = [];

function cssFor(state) {
  const feats = Object.entries(state.features).map(([t, on]) => `"${t}" ${on ? 1 : 0}`);
  const axes = Object.entries(state.axes).map(([t, v]) => `"${t}" ${v}`);
  return {
    fontFeatureSettings: feats.length ? feats.join(", ") : "normal",
    fontVariationSettings: axes.length ? axes.join(", ") : "normal",
  };
}

function applyStyle(card) {
  const css = cssFor(card.state);
  card.sample.style.fontFeatureSettings = css.fontFeatureSettings;
  card.sample.style.fontVariationSettings = css.fontVariationSettings;
  const parts = [];
  if (css.fontFeatureSettings !== "normal") parts.push(`font-feature-settings: ${css.fontFeatureSettings};`);
  if (css.fontVariationSettings !== "normal") parts.push(`font-variation-settings: ${css.fontVariationSettings};`);
  card.cssEl.textContent = parts.join(" ") || "（既定のまま）";
}

// applyGlobal は上の操作パネルの設定をすべてのカードに当て、保存する。
function applyGlobal() {
  applySampleStyle();
  applyFilter();
  saveSettings();
}

function applySampleStyle() {
  const size = $("#size").value;
  const lh = $("#lh").value;
  const ls = $("#ls").value;
  $("#size-out").textContent = size + "px";
  $("#lh-out").textContent = lh;
  $("#ls-out").textContent = ls + "em";
  const vertical = $("#vertical").checked;
  $("#fonts").classList.toggle("grid", $("#grid").checked);
  for (const c of cards) {
    c.sample.style.fontSize = size + "px";
    c.sample.style.lineHeight = lh;
    c.sample.style.letterSpacing = ls + "em";
    c.sample.classList.toggle("vertical", vertical);
  }
}

// applyFilter は「選んだものだけ」と絞り込みの文字列でカードを隠す。
function applyFilter() {
  const onlyPicked = $("#only-picked").checked;
  const filter = $("#filter").value.trim().toLowerCase();
  for (const c of cards) {
    const hay = `${c.font.family} ${c.font.style} ${c.font.file} ${c.font.group}`.toLowerCase();
    const hidden = (onlyPicked && !c.picked.checked) || (filter && !hay.includes(filter));
    c.el.hidden = hidden;
    c.el.classList.toggle("picked", c.picked.checked);
  }
}

function saveSettings() {
  save({
    text: textEl.value,
    size: $("#size").value,
    lh: $("#lh").value,
    ls: $("#ls").value,
    vertical: $("#vertical").checked,
    grid: $("#grid").checked,
    picked: pickedKeys(),
  });
}

// pickedKeys は保存する「選んだフォント」の一覧を返す。
// ポートが固定でオリジンが同じなので、別の preview で選んだものも同じ場所に入る。
// 今回出していないフォントの選択は消さずに残す（一覧を読む前に保存しても消えない）。
function pickedKeys() {
  const shown = new Set(cards.map((c) => key(c.font)));
  const kept = (saved.picked || []).filter((k) => !shown.has(k));
  return kept.concat(cards.filter((c) => c.picked.checked).map((c) => key(c.font)));
}

function key(font) {
  return `${font.group}/${font.file}`;
}

function setText() {
  for (const c of cards) c.sample.textContent = textEl.value;
  applyGlobal();
}

// featureTitle は機能のタグの説明を返す。
function featureTitle(tag) {
  if (FEATURE_NAMES[tag]) return FEATURE_NAMES[tag];
  if (tag.startsWith("ss")) return "Stylistic Set " + tag.slice(2);
  if (tag.startsWith("cv")) return "Character Variant " + tag.slice(2);
  return tag;
}

function buildFeatures(card) {
  const box = card.el.querySelector(".features");
  const { font } = card;
  if (font.guessed) {
    const note = document.createElement("span");
    note.className = "note";
    note.textContent = `${font.format} からは機能の一覧を読めないので、よく使うものを並べています。`;
    box.append(note);
  }
  if (!font.features.length) {
    const note = document.createElement("span");
    note.className = "note";
    note.textContent = "GSUB / GPOS の機能はありません。";
    box.append(note);
  }
  for (const tag of font.features) {
    const label = document.createElement("label");
    label.className = "feature";
    label.title = featureTitle(tag);
    const input = document.createElement("input");
    input.type = "checkbox";
    input.checked = DEFAULT_ON.has(tag);
    label.classList.toggle("on", input.checked);
    input.addEventListener("change", () => {
      label.classList.toggle("on", input.checked);
      if (input.checked === DEFAULT_ON.has(tag)) delete card.state.features[tag];
      else card.state.features[tag] = input.checked;
      applyStyle(card);
    });
    label.append(input, tag);
    box.append(label);
  }
}

function buildAxes(card) {
  const box = card.el.querySelector(".axes");
  for (const axis of card.font.axes) {
    if (axis.hidden) continue;
    const row = document.createElement("div");
    row.className = "axis";
    const name = document.createElement("span");
    name.textContent = `${axis.name || AXIS_NAMES[axis.tag] || axis.tag} (${axis.tag})`;
    const input = document.createElement("input");
    input.type = "range";
    input.min = axis.min;
    input.max = axis.max;
    input.step = axis.max - axis.min > 10 ? 1 : 0.1;
    input.value = axis.default;
    const out = document.createElement("output");
    out.textContent = axis.default;
    const reset = document.createElement("button");
    reset.type = "button";
    reset.textContent = "戻す";
    const update = () => {
      out.textContent = input.value;
      if (Number(input.value) === axis.default) delete card.state.axes[axis.tag];
      else card.state.axes[axis.tag] = input.value;
      applyStyle(card);
    };
    input.addEventListener("input", update);
    reset.addEventListener("click", () => {
      input.value = axis.default;
      update();
    });
    row.append(name, input, out, reset);
    box.append(row);
  }
}

function badge(text) {
  const b = document.createElement("span");
  b.className = "badge";
  b.textContent = text;
  return b;
}

async function main() {
  for (const [label, text] of PRESETS) {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.addEventListener("click", () => {
      textEl.value = text;
      setText();
    });
    $("#presets").append(b);
  }
  for (const [id, value] of [["size", saved.size], ["lh", saved.lh], ["ls", saved.ls]]) {
    if (value !== undefined) $("#" + id).value = value;
  }
  $("#vertical").checked = !!saved.vertical;
  $("#grid").checked = !!saved.grid;

  const res = await fetch("/api/fonts");
  const fonts = await res.json();
  const list = $("#fonts");
  const tpl = $("#card");
  const picked = new Set(saved.picked || []);
  if (!fonts.length) {
    list.innerHTML = '<p class="empty">フォントがありません。</p>';
    return;
  }
  for (const font of fonts) {
    const el = tpl.content.firstElementChild.cloneNode(true);
    const card = {
      font, el,
      sample: el.querySelector(".sample"),
      cssEl: el.querySelector(".css code"),
      picked: el.querySelector(".pick input"),
      state: { features: {}, axes: {} },
    };
    el.querySelector(".family").textContent = [font.family, font.style].filter(Boolean).join(" ");
    el.querySelector(".meta").textContent = font.group === font.file ? font.file : `${font.group} · ${font.file}`;
    const badges = el.querySelector(".badges");
    badges.append(badge(font.format));
    if (font.variable) badges.append(badge("可変"));
    card.picked.checked = picked.has(key(font));
    card.picked.addEventListener("change", applyGlobal);
    card.sample.textContent = textEl.value;
    card.sample.classList.add("loading");
    buildAxes(card);
    buildFeatures(card);
    applyStyle(card);
    cards.push(card);
    list.append(el);

    const family = `fontden-${font.id}`;
    const face = new FontFace(family, `url(/font/${font.id})`);
    face.load().then(
      (f) => {
        document.fonts.add(f);
        card.sample.style.fontFamily = `"${family}", system-ui`;
        card.sample.classList.remove("loading");
      },
      (err) => {
        const p = document.createElement("p");
        p.className = "error";
        p.textContent = `読み込めません: ${err.message || err}`;
        card.sample.after(p);
        card.sample.classList.remove("loading");
      },
    );
  }
  applyGlobal();
}

textEl.addEventListener("input", setText);
for (const id of ["size", "lh", "ls", "vertical", "only-picked", "grid", "filter"]) {
  $("#" + id).addEventListener("input", applyGlobal);
}
main().catch((err) => {
  $("#fonts").innerHTML = "";
  const p = document.createElement("p");
  p.className = "empty error";
  p.textContent = `フォントの一覧を読めません: ${err.message || err}`;
  $("#fonts").append(p);
});
