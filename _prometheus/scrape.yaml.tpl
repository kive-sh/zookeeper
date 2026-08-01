- job_name: kive:job
  metrics_path: /metrics
  scheme: http
  static_configs:
    - targets:
        - kive:port/{{ .Job }}_port_metrics
      labels:
        kive_job: kive:job
  metric_relabel_configs:
    # Prometheus uses RE2 (no Perl lookahead). Skip renaming `up` and names
    # already prefixed with zookeeper_ via a temporary marker label.
    - source_labels: [__name__]
      regex: 'up'
      target_label: __tmp_skip_prefix
      replacement: '1'
    - source_labels: [__name__]
      regex: 'zookeeper_.+'
      target_label: __tmp_skip_prefix
      replacement: '1'
    - source_labels: [__name__, __tmp_skip_prefix]
      regex: '(.+);'
      target_label: __name__
      replacement: 'zookeeper_${1}'
    - regex: '__tmp_skip_prefix'
      action: labeldrop
