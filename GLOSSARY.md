# Mini Slack

Mensajería de equipo en canales, con presencia y búsqueda. Es el vocabulario del
ejercicio 0010 del curso ¿Cómo funciona...?

## Language

**Persona**:
Quien usa el mini Slack, identificada solo por el nombre que elige.
_Avoid_: Cuenta, cliente

**Canal**:
Un espacio público con nombre único donde se conversa. Cualquier **Persona**
puede leerlo.
_Avoid_: Sala, grupo, chat

**Miembro**:
Una **Persona** que se unió a un **Canal** y por eso puede escribir en él. Quien
crea el canal ya es miembro.
_Avoid_: Participante, suscriptor

**Mensaje**:
Texto que un **Miembro** publica en un **Canal**.
_Avoid_: Post, evento

**Presencia**:
Si una **Persona** está online u offline ahora mismo. Está online mientras tenga
al menos una conexión viva, en cualquier **Canal**.
_Avoid_: Estado, última conexión

**Corte**:
Pérdida de conexión sin aviso. La **Presencia** sigue diciendo online hasta que
vence.
_Avoid_: Desconexión, logout
