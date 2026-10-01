{{/*
The URL the browser uses to reach the backend API. Defaults to the backend ingress;
fe.config.apiUrl overrides it, for a frontend whose API is served from elsewhere or proxied
onto the frontend's own host.
*/}}
{{- define "prognose.frontend.apiUrl" -}}
{{- if .Values.fe.config.apiUrl -}}
{{- .Values.fe.config.apiUrl -}}
{{- else -}}
{{- printf "https://%s%s" .Values.be.ingress.host .Values.be.ingress.path -}}
{{- end -}}
{{- end -}}

{{/*
The public address of the bundled Keycloak, including the path it is served on.
*/}}
{{- define "prognose.keycloak.url" -}}
{{- printf "https://%s%s" .Values.keycloak.ingress.host .Values.keycloak.httpRelativePath -}}
{{- end -}}

{{/*
imagePullSecrets for every pod, when any are configured.
*/}}
{{- define "prognose.imagePullSecrets" -}}
{{- with .Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end -}}

{{/*
The provisioners the backend announces to when be.staticProvisioners is set, each with its
address and the name of the variable holding its secret resolved. An entry naming
`provisioner: metal3` or `provisioner: ciscoSwitchPort` refers to the one this chart deploys,
and takes its address and secret from there.
*/}}
{{- define "prognose.staticProvisioners" -}}
{{- $root := . -}}
{{- $resolved := list -}}
{{- range .Values.be.staticProvisioners -}}
{{- $entry := dict "id" .id "name" .name "secretVariable" (printf "PROVISIONER_%v_SECRET" .id) -}}
{{- if .provisioner -}}
{{- $deployed := index $root.Values.provisioners .provisioner | required (printf "be.staticProvisioners: no provisioner %q in provisioners" .provisioner) -}}
{{- if not $deployed.enabled -}}
{{- fail (printf "be.staticProvisioners names provisioners.%s, which is not enabled" .provisioner) -}}
{{- end -}}
{{- $_ := set $entry "url" (printf "http://%s-provisioner-%s:8080/webhook" $root.Release.Name (include "prognose.provisionerSuffix" .provisioner)) -}}
{{- $_ := set $entry "secret" $deployed.webhookSecret -}}
{{- else -}}
{{- $_ := set $entry "url" (.url | required "be.staticProvisioners: each entry needs url, or provisioner") -}}
{{- $_ := set $entry "secret" (.secret | required "be.staticProvisioners: each entry needs secret, or provisioner") -}}
{{- end -}}
{{- with .eventTypes }}{{ $_ := set $entry "eventTypes" . }}{{ end -}}
{{- with .resourceTypes }}{{ $_ := set $entry "resourceTypes" . }}{{ end -}}
{{- with .sites }}{{ $_ := set $entry "sites" . }}{{ end -}}
{{- $resolved = append $resolved $entry -}}
{{- end -}}
{{- toJson $resolved -}}
{{- end -}}

{{/*
The name a provisioner's objects carry: metal3, or cisco-switch-port.
*/}}
{{- define "prognose.provisionerSuffix" -}}
{{- if eq . "ciscoSwitchPort" -}}cisco-switch-port{{- else -}}{{ . }}{{- end -}}
{{- end -}}

{{/*
Helper to generate the database URL.
*/}}
{{- define "prognose.database.url" -}}
{{- if .Values.postgresql.enabled -}}
{{- printf "jdbc:postgresql://%s-postgres-service:%d/%s" .Release.Name 5432 .Values.postgresql.auth.database -}}
{{- else -}}
{{- .Values.be.config.dbUrl | quote -}}
{{- end -}}
{{- end -}}

{{/*
Helper to generate the database username.
*/}}
{{- define "prognose.database.username" -}}
{{- if .Values.postgresql.enabled -}}
{{- .Values.postgresql.auth.username | b64enc | quote -}}
{{- else -}}
{{- .Values.be.secrets.dbUser | b64enc | quote -}}
{{- end -}}
{{- end -}}

{{/*
Helper to generate the database password.
*/}}
{{- define "prognose.database.password" -}}
{{- if .Values.postgresql.enabled -}}
{{- .Values.postgresql.auth.password | b64enc | quote -}}
{{- else -}}
{{- .Values.be.secrets.dbPassword | b64enc | quote -}}
{{- end -}}
{{- end -}}

{{/*
Common labels
Usage:
{{ include "prognose.labels" (dict "context" . "component" "backend") }}
*/}}
{{- define "prognose.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .context.Chart.Name .context.Chart.Version | quote }}
app.kubernetes.io/name: {{ .context.Chart.Name }}
app.kubernetes.io/instance: {{ .context.Release.Name }}
app.kubernetes.io/managed-by: {{ .context.Release.Service }}
{{- if .component }}
app.kubernetes.io/component: {{ .component }}
{{- end }}
{{- end -}}

{{/*
Selector labels
Usage:
{{ include "prognose.selectorLabels" (dict "context" . "component" "backend") }}
*/}}
{{- define "prognose.selectorLabels" -}}
app.kubernetes.io/name: {{ .context.Chart.Name }}
app.kubernetes.io/instance: {{ .context.Release.Name }}
{{- if .component }}
app.kubernetes.io/component: {{ .component }}
{{- end }}
{{- end -}}
