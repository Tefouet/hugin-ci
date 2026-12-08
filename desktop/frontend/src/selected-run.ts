import type { LogChunk, RunDetail } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";

interface SelectionIO {
  detail(): PromiseLike<RunDetail>;
  log(offset: number): PromiseLike<LogChunk>;
  show(detail: RunDetail): void;
  append(text: string): void;
  gone(): void;
}

// A selection owns its byte offset. Serialize ticks so a completion event that
// arrives during a read still gets its final detail and log after that read.
export class SelectedRun {
  private offset = 0;
  private closed = false;
  private finished = false;
  private state?: string;
  private pending = false;
  private needsDetail = false;
  private reading?: Promise<void>;

  private readonly io: SelectionIO;

  constructor(io: SelectionIO) {
    this.io = io;
  }

  close() {
    this.closed = true;
  }

  refresh(detail: boolean): Promise<void> {
    if (this.closed || this.finished || (!detail && this.state !== "running")) return Promise.resolve();
    this.pending = true;
    this.needsDetail ||= detail;
    this.reading ??= this.read().finally(() => { this.reading = undefined; });
    return this.reading;
  }

  private async read() {
    while (this.pending && !this.closed && !this.finished) {
      this.pending = false;
      let final = false;
      if (this.needsDetail) {
        this.needsDetail = false;
        const detail = await this.io.detail();
        if (this.closed) return;
        this.io.show(detail);
        const previous = this.state;
        this.state = detail.Row.State;
        final = detail.Row.Code != null;
        if (this.state === "interrupted" && previous === this.state) continue;
      }
      while (!this.closed) {
        const chunk = await this.io.log(this.offset);
        if (this.closed) return;
        if (chunk.Gone) {
          this.io.gone();
          break;
        }
        if (chunk.Next <= this.offset) break;
        this.offset = chunk.Next;
        if (chunk.Data) this.io.append(chunk.Data);
      }
      this.finished = final;
    }
  }
}
