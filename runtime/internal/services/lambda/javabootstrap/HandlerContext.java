/** Minimal Lambda context for local subprocess invoke (not AWS parity). */
public final class HandlerContext {
    private final long deadlineMs;

    HandlerContext(long deadlineMs) {
        this.deadlineMs = deadlineMs;
    }

    public String getFunctionName() {
        return System.getenv("AWS_LAMBDA_FUNCTION_NAME");
    }

    public String getFunctionVersion() {
        return "$LATEST";
    }

    public String getInvokedFunctionArn() {
        return System.getenv("AWS_LAMBDA_FUNCTION_ARN");
    }

    public int getMemoryLimitInMB() {
        String v = System.getenv("AWS_LAMBDA_FUNCTION_MEMORY_SIZE");
        if (v == null || v.isEmpty()) {
            return 128;
        }
        try {
            return Integer.parseInt(v);
        } catch (NumberFormatException e) {
            return 128;
        }
    }

    public String getAwsRequestId() {
        String id = System.getenv("AWS_REQUEST_ID");
        return id != null && !id.isEmpty() ? id : "simulith-local";
    }

    public int getRemainingTimeInMillis() {
        return (int) Math.max(0, deadlineMs - System.currentTimeMillis());
    }
}
