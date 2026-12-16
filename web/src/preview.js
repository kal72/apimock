import { clone } from './flow.js';
import { normalizeCondition } from './conditions.js';

export function formatValue(value) {
  if (typeof value !== 'string') return JSON.stringify(value, null, 2) ?? '';
  try { return JSON.stringify(JSON.parse(value), null, 2); } catch { return value; }
}

export function formatFileSize(bytes) {
  const n = Number(bytes || 0);
  if (!Number.isFinite(n) || n <= 0) return '0 B';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(2)} MB`;
}

export function httpStatusText(status) {
  const map = {
    200: 'OK', 201: 'Created', 202: 'Accepted', 204: 'No Content',
    301: 'Moved Permanently', 302: 'Found', 304: 'Not Modified',
    400: 'Bad Request', 401: 'Unauthorized', 403: 'Forbidden', 404: 'Not Found',
    405: 'Method Not Allowed', 408: 'Request Timeout', 409: 'Conflict',
    422: 'Unprocessable Entity', 429: 'Too Many Requests',
    500: 'Internal Server Error', 502: 'Bad Gateway', 503: 'Service Unavailable', 504: 'Gateway Timeout'
  };
  return map[status] || '';
}

export function pathPreview(endpoint, row, baseURL) {
  const nodes = new Map(endpoint.flow.nodes.map(node => [node.id, node]));
  const request = endpoint.flow.nodes.find(node => node.type === 'request');
  const response = nodes.get(row.responseID);
  const headers = {};
  let delay = 0;
  for (const id of row.pathIDs) {
    const node = nodes.get(id);
    if (['headers', 'response'].includes(node.type)) {
      for (const [key, value] of Object.entries(node.config.headers || {})) {
        const previous = Object.keys(headers).find(name => name.toLowerCase() === key.toLowerCase());
        if (previous) delete headers[previous];
        Object.defineProperty(headers, key, { value, enumerable: true, configurable: true });
      }
    }
    if (['delay', 'response'].includes(node.type)) delay += node.config.delay_ms || 0;
  }
  return {
    name: endpoint.name, method: endpoint.method, path: endpoint.path, url: baseURL + endpoint.path,
    example: clone(request.config.example || {}),
    conditions: row.conditions.map(item => ({ matched: item.matched, ...normalizeCondition(nodes.get(item.id).config) })),
    responseMode: response.config.response_mode || 'static',
    fileID: response.config.file_id || '',
    fileName: response.config.file_name || '',
    fileContentType: response.config.file_content_type || '',
    fileSize: response.config.file_size || 0,
    fileDisposition: response.config.file_disposition || 'attachment',
    status: response.config.status,
    statusText: httpStatusText(response.config.status),
    delay, headers, body: response.config.body || '', isDefault: row.isDefault
  };
}
