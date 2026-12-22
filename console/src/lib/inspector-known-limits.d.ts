export type KnownLimitMatch = {
  message: string;
  matrixUrl: string;
};

export function lookupKnownLimit(service: string, action: string): KnownLimitMatch | null;

export function isFailedInspectorRequest(req: {
  statusCode: number;
  error?: string | null;
}): boolean;

export const limitsData: {
  matrixUrl: string;
  entries: Array<{
    matrixSection: string;
    services: string[];
    operation: string;
    status: string;
    message: string;
    matrixAnchor: string;
  }>;
};
