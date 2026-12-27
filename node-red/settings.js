module.exports = {
    flowFile: process.env.FLOWS_FILE || "flows.json",
    uiPort: Number(process.env.PORT) || 1880,
    credentialSecret: process.env.NODE_RED_CREDENTIAL_SECRET || false,
    logging: {
        console: {
            level: process.env.NODE_RED_LOG_LEVEL || "info",
            metrics: false,
            audit: false,
        },
    },
    editorTheme: {
        projects: {
            enabled: false,
        },
    },
};
