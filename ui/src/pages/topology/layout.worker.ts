import {
  buildLayout,
  type LayoutReply,
  type LayoutRequest,
} from '@mustardseednetworks/topology-map';

addEventListener('message', (event: MessageEvent<LayoutRequest>) => {
  const { id, nodes, links, mode, expanded } = event.data;
  const reply: LayoutReply = { id, layout: buildLayout(nodes, links, mode, expanded) };
  postMessage(reply);
});
