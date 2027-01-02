export type Method =
    | 'get'
    | 'GET'
    | 'delete'
    | 'DELETE'
    | 'head'
    | 'HEAD'
    | 'options'
    | 'OPTIONS'
    | 'post'
    | 'POST'
    | 'put'
    | 'PUT'
    | 'patch'
    | 'PATCH';

/**
 * Parse route parameters for responseType
 */
const reg = /:[a-z|A-Z]+/g;

export function parseParams(url: string): Array<string> {
    const ps = url.match(reg);
    if (!ps) {
        return [];
    }
    return ps.map((k) => k.replace(/:/, ''));
}

/**
 * Generate url and parameters
 * @param url
 * @param params
 */
export function genUrl(url: string, params: any) {
    if (!params) {
        return url;
    }

    const ps = parseParams(url);
    ps.forEach((k) => {
        const reg = new RegExp(`:${k}`);
        url = url.replace(reg, params[k]);
    });

    return appendQuery(url, params, ps);
}

function appendQuery(url: string, params: any, pathKeys: string[] = []) {
    if (!params) {
        return url;
    }

    const query: Array<string> = [];
    for (const key of Object.keys(params)) {
        if (pathKeys.indexOf(key) === -1) {
            const values = Array.isArray(params[key]) ? params[key] : [params[key]];
            for (const value of values) {
                // skip optional parameters that are not set
                if (value !== undefined && value !== null) {
                    query.push(`${encodeURIComponent(key)}=${encodeURIComponent(value)}`);
                }
            }
        }
    }

    return url + (query.length > 0 ? `?${query.join('&')}` : '');
}

export async function request({
    method,
    url,
    data,
    config = {}
}: {
    method: Method;
    url: string;
    data?: unknown;
    config?: unknown;
}) {
    const response = await fetch(url, {
        method: method.toLocaleUpperCase(),
        credentials: 'include',
        headers: {
            'Content-Type': 'application/json'
        },
        body: data ? JSON.stringify(data) : undefined,
        // @ts-ignore
        ...config
    });

    return response.json();
}

function api<T>(
    method: Method,
    url: string,
    req?: any,
    config?: unknown
): Promise<T> {
    if (url.match(/:/) || method.match(/delete/i)) {
        url = genUrl(url, req?.params || req?.forms);
    }
    method = method.toLocaleLowerCase() as Method;

    switch (method) {
        case 'delete':
            return request({method: 'delete', url, data: req, config});
        case 'put':
            return request({method: 'put', url, data: req, config});
        case 'post':
            return request({method: 'post', url, data: req, config});
        case 'patch':
            return request({method: 'patch', url, data: req, config});
        default:
            return request({method: 'post', url, data: req, config});
    }
}

export const webapi = {
    // a GET request can't have a body, so it only takes query parameters and headers
    get<T>(url: string, params?: unknown, headers?: unknown): Promise<T> {
        return request({method: 'get', url: appendQuery(url, params), config: {headers}});
    },
    delete<T>(url: string, req?: unknown, config?: unknown): Promise<T> {
        return api<T>('delete', url, req, config);
    },
    put<T>(url: string, req?: unknown, config?: unknown): Promise<T> {
        return api<T>('put', url, req, config);
    },
    post<T>(url: string, req?: unknown, config?: unknown): Promise<T> {
        return api<T>('post', url, req, config);
    },
    patch<T>(url: string, req?: unknown, config?: unknown): Promise<T> {
        return api<T>('patch', url, req, config);
    }
};

export default webapi
