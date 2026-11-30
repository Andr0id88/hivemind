// Which list the list keys act in, for where focus is.
import { test } from "node:test";
import assert from "node:assert/strict";
import { listOf } from "../src/lib/keys/listof.ts";

// Stand-ins for elements: a tag, marks, and a parent.
type El = { tag: string; marks: string[]; parent?: El };
const el = (tag: string, marks: string[] = [], parent?: El): El => ({ tag, marks, parent });
const fake = (e: El): any => ({
  tagName: e.tag.toUpperCase(),
  hasAttribute: (a: string) => e.marks.includes(a),
  isContentEditable: false,
  parentElement: e.parent ? fake(e.parent) : null,
  _e: e,
});

test("an item that is itself the button: its list", () => {
  const list = el("ul", ["data-list"]);
  const item = el("button", ["data-item"], el("li", [], list));
  assert.equal(listOf(fake(item))?._e, list);
});

test("text inside an item (a span in it): its list", () => {
  const list = el("ul", ["data-list"]);
  const span = el("span", [], el("div", ["data-item"], list));
  assert.equal(listOf(fake(span))?._e, list);
});

test("a button inside an item (a card's Remove): not the list, so Enter presses it", () => {
  const list = el("div", ["data-list"]);
  const remove = el("button", [], el("article", ["data-item"], list));
  assert.equal(listOf(fake(remove)), null);
  const input = el("input", [], el("article", ["data-item"], list));
  assert.equal(listOf(fake(input)), null);
});

test("outside any item: no list", () => {
  assert.equal(listOf(fake(el("button", [], el("div", ["data-list"])))), null);
  assert.equal(listOf(null), null);
});
