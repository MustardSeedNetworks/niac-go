import {
  buildLayout,
  type LayoutReply,
  type LayoutRequest,
} from '@mustardseednetworks/topology-map';

addEventListener('message', (event: MessageEvent<LayoutRequest>) => {
  const { id, nodes, links, mode } = event.data;
  const reply: LayoutReply = { id, layout: buildLayout(nodes, links, mode) };
  postMessage(reply);
});
