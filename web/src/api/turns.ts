// Lets only so many calls run at once. The others wait their turn, and one
// that finds the queue full fails at once instead of making it longer.
export function inTurn(atOnce: number, waitingAtMost: number) {
  let running = 0;
  const waiting: (() => void)[] = [];
  return async <T>(work: () => Promise<T>): Promise<T> => {
    if (running < atOnce) {
      running += 1;
    } else if (waiting.length < waitingAtMost) {
      await new Promise<void>((start) => waiting.push(start));
    } else {
      throw new Error(`${waitingAtMost} calls already wait their turn`);
    }
    try {
      return await work();
    } finally {
      // The next one takes this one's place.
      const next = waiting.shift();
      if (next) {
        next();
      } else {
        running -= 1;
      }
    }
  };
}
