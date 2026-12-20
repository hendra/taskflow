import { TaskFlowClient } from '../../sdk/typescript/src/index'

const client = new TaskFlowClient(process.env.TASKFLOW_URL || 'http://localhost:8080', process.env.TASKFLOW_API_KEY || '')
const projectId = process.env.TASKFLOW_PROJECT_ID || ''

async function main() {
  const job = await client.submitJob(projectId, { type: 'report.generate', queue: 'default', payload: { report: 'daily' } })
  console.log(job)
}

main().catch(console.error)
