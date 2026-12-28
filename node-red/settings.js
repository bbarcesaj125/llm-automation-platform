module.exports = {
    flowFile: process.env.FLOWS_FILE || "flows.json",
    uiPort: Number(process.env.PORT) || 1880,
    credentialSecret: process.env.NODE_RED_CREDENTIAL_SECRET || false,
    telemetry: {
        // Do not prompt for telemetry consent or show update notifications.
        enabled: false,
        updateNotification: false,
    },
    logging: {
        console: {
            level: process.env.NODE_RED_LOG_LEVEL || "info",
            metrics: false,
            audit: false,
        },
    },
    editorTheme: {
        // Disable Welcome to Node-RED tours shown per release.
        tours: false,
        projects: {
            enabled: false,
        },
    },
};
