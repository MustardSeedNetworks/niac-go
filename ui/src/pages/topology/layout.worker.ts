import { buildLayout } from './buildLayout';
import type { LayoutReply, LayoutRequest } from './layoutWorker';

addEventListener('message', (event: MessageEvent<LayoutRequest>) => {
  const { id, nodes, links, mode } = event.data;
  const reply: LayoutReply = { id, layout: buildLayout(nodes, links, mode) };
  postMessage(reply);
});
