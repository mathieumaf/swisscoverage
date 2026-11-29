{{/* The labels of every resource of the release. */}}
{{- define "swisscoverage.labels" -}}
app.kubernetes.io/name: swisscoverage
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/part-of: swisscoverage
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{/*
The environment of a program that connects to the database as a role: the
address of the primary, over TLS checked against the cluster's own
authority, and the role's name and password from its secret, which the
driver reads from PGUSER and PGPASSWORD.
*/}}
{{- define "swisscoverage.databaseEnv" -}}
- name: DATABASE_URL
  value: {{ printf "postgres://%s-rw:5432/swisscoverage?sslmode=verify-full&sslrootcert=/etc/swisscoverage/database/ca.crt" .root.Values.database.cluster | quote }}
- name: PGUSER
  valueFrom:
    secretKeyRef:
      name: {{ .secret }}
      key: username
- name: PGPASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ .secret }}
      key: password
{{- end -}}

{{/* The authority that signed the database's certificate. */}}
{{- define "swisscoverage.databaseCA" -}}
- name: database-ca
  secret:
    secretName: {{ printf "%s-ca" .Values.database.cluster }}
    items:
      - key: ca.crt
        path: ca.crt
{{- end -}}

{{/* What every container of the chart runs with. */}}
{{- define "swisscoverage.containerSecurity" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end -}}

{{- define "swisscoverage.podSecurity" -}}
runAsNonRoot: true
runAsUser: 65532
runAsGroup: 65532
seccompProfile:
  type: RuntimeDefault
{{- end -}}
