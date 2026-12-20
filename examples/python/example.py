import os
from taskflow_client.client import TaskFlowClient

client = TaskFlowClient(os.environ.get("TASKFLOW_URL", "http://localhost:8080"), os.environ["TASKFLOW_API_KEY"])
project_id = os.environ["TASKFLOW_PROJECT_ID"]

job = client.submit_job(project_id, {"type": "email.send", "queue": "default", "payload": {"to": "user@example.com"}})
print(job)
