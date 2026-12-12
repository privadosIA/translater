// Arranca Swagger UI con el contrato del propio servidor. Todo sale del mismo
// origen: la página no pide nada a otros servidores.
window.addEventListener('load', function () {
  window.ui = SwaggerUIBundle({
    url: '/api/openapi.json',
    dom_id: '#swagger-ui',
    deepLinking: true,
    // Sin esto, Swagger UI consulta validator.swagger.io: una petición externa.
    validatorUrl: null,
    // El token que se escribe en «Authorize» vive solo en la página.
    persistAuthorization: false,
    presets: [SwaggerUIBundle.presets.apis],
    layout: 'BaseLayout',
  });
});
