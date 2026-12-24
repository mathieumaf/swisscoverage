import { expect, test } from "bun:test";
import { inTurn } from "./turns";

test("runs so many at once, then the others in turn, and refuses beyond the queue", async () => {
  const turn = inTurn(2, 1);
  const started: string[] = [];
  const ends = new Map<string, () => void>();
  const call = (name: string) =>
    turn(async () => {
      started.push(name);
      await new Promise<void>((end) => ends.set(name, end));
      return name;
    });

  const first = call("first");
  const second = call("second");
  const third = call("third");
  await expect(call("fourth")).rejects.toThrow("already wait");
  expect(started).toEqual(["first", "second"]);

  ends.get("first")?.();
  expect(await first).toBe("first");
  await Bun.sleep(0);
  expect(started).toEqual(["first", "second", "third"]);

  ends.get("second")?.();
  ends.get("third")?.();
  expect(await Promise.all([second, third])).toEqual(["second", "third"]);
});

test("gives the place back when a call fails", async () => {
  const turn = inTurn(1, 0);
  await expect(
    turn(() => Promise.reject(new Error("no answer"))),
  ).rejects.toThrow("no answer");
  expect(await turn(() => Promise.resolve("next"))).toBe("next");
});
