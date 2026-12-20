package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Metrics struct {
	JobsSubmitted    *prometheus.CounterVec
	JobsCompleted    *prometheus.CounterVec
	JobsFailed       *prometheus.CounterVec
	JobRetries       *prometheus.CounterVec
	JobExecution     *prometheus.HistogramVec
	JobQueueWait     *prometheus.HistogramVec
	QueueDepth       *prometheus.GaugeVec
	WorkersActive    prometheus.Gauge
	WorkerHeartbeats *prometheus.CounterVec
	LeasesExpired    prometheus.Counter
	SchedulerRuns    *prometheus.CounterVec
	SchedulerDelay   prometheus.Histogram
	APILatency       *prometheus.HistogramVec
	APIErrors        *prometheus.CounterVec
}

func NewMetrics(reg prometheus.Registerer) *Metrics {
	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	f := promauto.With(reg)
	return &Metrics{
		JobsSubmitted:    f.NewCounterVec(prometheus.CounterOpts{Name: "taskflow_jobs_submitted_total", Help: "Total jobs submitted."}, []string{"queue", "type"}),
		JobsCompleted:    f.NewCounterVec(prometheus.CounterOpts{Name: "taskflow_jobs_completed_total", Help: "Total jobs completed successfully."}, []string{"queue", "type"}),
		JobsFailed:       f.NewCounterVec(prometheus.CounterOpts{Name: "taskflow_jobs_failed_total", Help: "Total jobs failed."}, []string{"queue", "type"}),
		JobRetries:       f.NewCounterVec(prometheus.CounterOpts{Name: "taskflow_job_retries_total", Help: "Total job retries scheduled."}, []string{"queue", "type"}),
		JobExecution:     f.NewHistogramVec(prometheus.HistogramOpts{Name: "taskflow_job_execution_duration_seconds", Help: "Job execution duration.", Buckets: prometheus.DefBuckets}, []string{"queue", "type"}),
		JobQueueWait:     f.NewHistogramVec(prometheus.HistogramOpts{Name: "taskflow_job_queue_wait_seconds", Help: "Time from runnable to start.", Buckets: prometheus.DefBuckets}, []string{"queue"}),
		QueueDepth:       f.NewGaugeVec(prometheus.GaugeOpts{Name: "taskflow_queue_depth", Help: "Current queue depth by status."}, []string{"queue", "status"}),
		WorkersActive:    f.NewGauge(prometheus.GaugeOpts{Name: "taskflow_workers_active", Help: "Active workers."}),
		WorkerHeartbeats: f.NewCounterVec(prometheus.CounterOpts{Name: "taskflow_worker_heartbeats_total", Help: "Worker heartbeats."}, []string{"worker"}),
		LeasesExpired:    f.NewCounter(prometheus.CounterOpts{Name: "taskflow_leases_expired_total", Help: "Expired leases recovered."}),
		SchedulerRuns:    f.NewCounterVec(prometheus.CounterOpts{Name: "taskflow_scheduler_runs_total", Help: "Scheduler occurrences processed."}, []string{"result"}),
		SchedulerDelay:   f.NewHistogram(prometheus.HistogramOpts{Name: "taskflow_scheduler_delay_seconds", Help: "Scheduler delay.", Buckets: prometheus.DefBuckets}),
		APILatency:       f.NewHistogramVec(prometheus.HistogramOpts{Name: "taskflow_http_request_duration_seconds", Help: "HTTP request latency.", Buckets: prometheus.DefBuckets}, []string{"method", "route", "status"}),
		APIErrors:        f.NewCounterVec(prometheus.CounterOpts{Name: "taskflow_http_errors_total", Help: "HTTP errors."}, []string{"method", "route", "status"}),
	}
}
