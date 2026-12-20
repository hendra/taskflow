export type CreateJobRequest = {
  type: string;
  queue?: string;
  priority?: number;
  payload?: unknown;
  idempotency_key?: string;
  max_attempts?: number;
  timeout_seconds?: number;
};

export class TaskFlowClient {
  constructor(private baseUrl: string, private apiKey: string) {}

  private async req<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await fetch(`${this.baseUrl}${path}`, {
      method,
      headers: { 'Content-Type': 'application/json', 'Authorization': `Bearer ${this.apiKey}` },
      body: body ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) throw new Error(`TaskFlow API ${res.status}: ${await res.text()}`);
    return res.json() as Promise<T>;
  }

  submitJob(projectId: string, req: CreateJobRequest) {
    return this.req<{ data: any }>('POST', `/api/v1/projects/${projectId}/jobs`, req);
  }
  getJob(projectId: string, jobId: string) {
    return this.req<{ data: any }>('GET', `/api/v1/projects/${projectId}/jobs/${jobId}`);
  }
  cancelJob(projectId: string, jobId: string) {
    return this.req<{ data: any }>('POST', `/api/v1/projects/${projectId}/jobs/${jobId}/cancel`, {});
  }
  retryJob(projectId: string, jobId: string) {
    return this.req<{ data: any }>('POST', `/api/v1/projects/${projectId}/jobs/${jobId}/retry`, {});
  }
}
