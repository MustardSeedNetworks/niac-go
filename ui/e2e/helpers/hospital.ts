import { type APIRequestContext, expect } from '@playwright/test';

const SIM_INTERFACE = 'e2e-dry-run0';

export async function startHospital(request: APIRequestContext, baseURL: string): Promise<number> {
  const packs = (await (await request.get(`${baseURL}/api/v1/scenario/packs`)).json()) as {
    id: string;
    request: { attachmentName: string };
  }[];
  const hospital = packs.find((pack) => pack.id === 'hospital');
  if (!hospital) throw new Error('the hospital pack is no longer shipped');
  const { token } = (await (await request.get(`${baseURL}/api/v1/csrf-token`)).json()) as {
    token: string;
  };
  const generated = await request.post(`${baseURL}/api/v1/scenario/generate`, {
    headers: { 'X-Csrf-Token': token },
    data: hospital.request,
  });
  expect(generated.ok(), await generated.text()).toBe(true);
  const { content } = (await generated.json()) as { content: string };
  const start = await request.post(`${baseURL}/api/v1/simulation`, {
    headers: { 'X-Csrf-Token': token },
    data: {
      interface: SIM_INTERFACE,
      attachment: hospital.request.attachmentName,
      attachmentMode: 'access',
      accessVlan: 200,
      configData: content,
    },
  });
  expect(start.ok(), await start.text()).toBe(true);
  return ((await start.json()) as { deviceCount: number }).deviceCount;
}
