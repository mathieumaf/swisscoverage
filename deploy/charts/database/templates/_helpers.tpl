{{/* The labels of every resource of the release. */}}
{{- define "database.labels" -}}
app.kubernetes.io/name: swisscoverage-database
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/part-of: swisscoverage
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{/* The name of a secret: the value given, or `<release>-<suffix>`. */}}
{{- define "database.secret" -}}
{{- .value | default (printf "%s-%s" .root.Release.Name .suffix) -}}
{{- end -}}

{{/* The name this cluster's backups go under in the object store. */}}
{{- define "database.serverName" -}}
{{- .Values.backups.serverName | default .Release.Name -}}
{{- end -}}
