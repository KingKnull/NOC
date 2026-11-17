type Clock = {
  set: (callback: () => void, delay: number) => ReturnType<typeof setTimeout>;
  clear: (timer: ReturnType<typeof setTimeout>) => void;
};
const clock: Clock = { set: (callback, delay) => setTimeout(callback, delay), clear: timer => clearTimeout(timer) };

// Changes arriving continuously must neither postpone refresh forever nor
// start overlapping reads. Retain one trailing request while a read is active.
export class OperationalRefresh<T> {
  private timer: ReturnType<typeof setTimeout> | null = null;
  private running: Promise<T | undefined> | null = null;
  private runningGeneration = 0;
  private generation = 0;
  private dirty = false;

  constructor(private read: () => Promise<T>, private onError: (cause: unknown) => void, private scheduler: Clock = clock) {}

  notify() {
    this.dirty = true;
    if (!this.running) this.schedule();
  }

  private schedule() {
    if (this.timer !== null) return;
    this.timer = this.scheduler.set(() => {
      this.timer = null;
      void this.run();
    }, 180);
  }

  private run(): Promise<T | undefined> {
    if (this.running) return this.running;
    this.dirty = false;
    const generation = this.generation;
    this.runningGeneration = generation;
    const pending = Promise.resolve().then(this.read).catch(cause => {
      if (generation === this.generation) this.onError(cause);
      return undefined;
    }).finally(() => {
      if (this.running === pending) this.running = null;
      if (this.dirty) this.schedule();
    });
    this.running = pending;
    return pending;
  }

  refresh(): Promise<T | undefined> {
    if (this.timer !== null) this.scheduler.clear(this.timer);
    this.timer = null;
    if (this.running) {
      if (this.runningGeneration === this.generation) return this.running;
      const generation = this.generation;
      return this.running.then(() => generation === this.generation ? this.refresh() : undefined);
    }
    return this.run();
  }

  cancel() {
    ++this.generation;
    this.dirty = false;
    if (this.timer !== null) this.scheduler.clear(this.timer);
    this.timer = null;
  }
}
