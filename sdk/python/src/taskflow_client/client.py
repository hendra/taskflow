import requests


class TaskFlowClient:
    def __init__(self, base_url: str, api_key: str, timeout: int = 30):
        self.base_url = base_url.rstrip("/")
        self.session = requests.Session()
        self.session.headers.update({
            "Authorization": f"Bearer {api_key}",
            "Content-Type": "application/json",
        })
        self.timeout = timeout

    def _req(self, method: str, path: str, json=None):
        r = self.session.request(method, self.base_url + path, json=json, timeout=self.timeout)
        r.raise_for_status()
        return r.json()

    def submit_job(self, project_id: str, payload: dict):
        return self._req("POST", f"/api/v1/projects/{project_id}/jobs", json=payload)

    def get_job(self, project_id: str, job_id: str):
        return self._req("GET", f"/api/v1/projects/{project_id}/jobs/{job_id}")

    def cancel_job(self, project_id: str, job_id: str):
        return self._req("POST", f"/api/v1/projects/{project_id}/jobs/{job_id}/cancel", json={})

    def retry_job(self, project_id: str, job_id: str):
        return self._req("POST", f"/api/v1/projects/{project_id}/jobs/{job_id}/retry", json={})
