import assert from "node:assert/strict";
import test from "node:test";
import { layoutBoxes } from "../src/graph.ts";

const job = (ID, ...Needs) => ({ ID, Needs });
const size = { width: 100, height: 40, columnGap: 30, rowGap: 10 };

test("lays out the diamond and keeps the unresolved column last", () => {
  const result = layoutBoxes([
    [job("a")], [job("b", "a"), job("c", "a")], [job("d", "b", "c")],
  ], [job("x", "missing")], size);
  assert.deepEqual(result.boxes.map(({ id, x, y }) => [id, x, y]), [
    ["a", 0, 0], ["b", 130, 0], ["c", 130, 50], ["d", 260, 0], ["x", 390, 0],
  ]);
  assert.deepEqual(result.edges.map(({ from, to }) => [from, to]), [
    ["a", "b"], ["a", "c"], ["b", "d"], ["c", "d"],
  ]);
});

test("draws only declared needs and keeps edges between unresolved jobs", () => {
  const { edges } = layoutBoxes([[job("Build"), job("lint")], [job("test", "build")]],
    [job("x", "y"), job("y", "x", "unknown")], size);
  assert.deepEqual(edges.map(({ from, to }) => [from, to]), [
    ["Build", "test"], ["y", "x"], ["x", "y"],
  ]);
});

test("wraps a workflow of independent jobs into rows", () => {
  const jobs = ["a", "b", "c", "d", "e"].map(id => job(id));
  const { boxes, edges } = layoutBoxes([jobs], [], size, 2);
  assert.deepEqual(boxes.map(({ id, x, y }) => [id, x, y]), [
    ["a", 0, 0], ["b", 130, 0], ["c", 0, 50], ["d", 130, 50], ["e", 0, 100],
  ]);
  assert.equal(edges.length, 0);
});

test("keeps the column layout as soon as one job has a dependency", () => {
  const { boxes } = layoutBoxes([[job("a"), job("b")], [job("c", "a")]], [], size, 4);
  assert.deepEqual(boxes.map(({ id, x, y }) => [id, x, y]), [
    ["a", 0, 0], ["b", 0, 50], ["c", 130, 0],
  ]);
});
