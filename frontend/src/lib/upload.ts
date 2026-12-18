// Sends a file answer with progress, which fetch can't report (D-40, D-181).
import { ApiError } from './api';
import type { FileRef } from './poll/types';

export function sendFileTo(url: string, file: Blob, name: string, onProgress?: (p: number) => void, headers: Record<string, string> = {}): Promise<{ value: { file: FileRef } }> {
	return new Promise((resolve, reject) => {
		const x = new XMLHttpRequest();
		x.open('POST', url);
		x.setRequestHeader('X-Requested-With', 'fetch');
		x.setRequestHeader('Content-Type', file.type || 'application/octet-stream');
		x.setRequestHeader('X-File-Name', encodeURIComponent(name));
		for (const [k, v] of Object.entries(headers)) x.setRequestHeader(k, v);
		x.upload.onprogress = (e) => e.lengthComputable && onProgress?.(e.loaded / e.total);
		x.onload = () => {
			let data: any;
			try {
				data = JSON.parse(x.responseText);
			} catch {
				data = undefined;
			}
			if (x.status >= 200 && x.status < 300) resolve(data);
			else reject(new ApiError(x.status, data?.code ?? 'error', data?.fields?.file ?? data?.message ?? 'Upload failed', data?.fields ?? {}));
		};
		x.onerror = () => reject(new ApiError(0, 'network', 'Upload failed: check your connection'));
		x.send(file);
	});
}
