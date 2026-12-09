import { buildLayout } from '../pages/topology/buildLayout';
import type { LayoutReply, LayoutRequest } from '../pages/topology/layoutWorker';

/** jsdom has no Worker: answer each request on a later task, as a worker does. */
export class FakeLayoutWorker extends EventTarget {
  static created: FakeLayoutWorker[] = [];
  terminated = false;
  failNext = false;
  constructor() {
    super();
    FakeLayoutWorker.created.push(this);
  }
  postMessage(request: LayoutRequest) {
    const fail = this.failNext;
    this.failNext = false;
    setTimeout(() => {
      if (fail) {
        this.dispatchEvent(new ErrorEvent('error', { message: 'layout failed' }));
        return;
      }
      const reply: LayoutReply = {
        id: request.id,
        layout: buildLayout(request.nodes, request.links, request.mode),
      };
      this.dispatchEvent(new MessageEvent('message', { data: reply }));
    }, 0);
  }
  terminate() {
    this.terminated = true;
  }
}
