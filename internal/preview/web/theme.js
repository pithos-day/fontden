"use strict";

// ライト / ダークの切り替え。ページが描かれる前に data-theme を付けるため、<head> で読む。
// 選んでいないときは OS の設定（prefers-color-scheme）に従う。
(() => {
  const KEY = "fontden-preview-theme";
  const root = document.documentElement;
  const dark = matchMedia("(prefers-color-scheme: dark)");

  try {
    const t = localStorage.getItem(KEY);
    if (t === "light" || t === "dark") root.dataset.theme = t;
  } catch {
    // 読めなければ OS の設定に従う。
  }

  const current = () => root.dataset.theme || (dark.matches ? "dark" : "light");

  function label(btn) {
    const next = current() === "dark" ? "light" : "dark";
    btn.textContent = current() === "dark" ? "☾" : "☀";
    btn.title = next === "dark" ? "ダークテーマにする" : "ライトテーマにする";
    btn.setAttribute("aria-label", btn.title);
  }

  document.addEventListener("DOMContentLoaded", () => {
    const btn = document.getElementById("theme");
    label(btn);
    dark.addEventListener("change", () => label(btn));
    btn.addEventListener("click", () => {
      const next = current() === "dark" ? "light" : "dark";
      root.dataset.theme = next;
      try {
        localStorage.setItem(KEY, next);
      } catch {
        // 保存できなくても切り替えは効く。
      }
      label(btn);
    });
  });
})();
