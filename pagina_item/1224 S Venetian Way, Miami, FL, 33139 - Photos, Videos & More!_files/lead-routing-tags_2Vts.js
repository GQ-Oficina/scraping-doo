/**
 * Store a lead routing tag to session storage.
 */
$('a.ask-question, a.showing-request, a#ask-question, a#showing-request').on('storeLrTag', function (e, data) {
    e.stopPropagation();
    sessionStorage.setItem('lead_routing', JSON.stringify(data));
});


/**
 * Add lead routing tag to form
 */
$('#login_modal').on('addLrTag', function (e) {

    var form = $(this).children().find('form');
    var leadRouting = JSON.parse(sessionStorage.getItem('lead_routing'));

    if (leadRouting && leadRouting.hasOwnProperty('routingTag')) {
        var tagField = $('<input>').attr({
            id: 'routing-tag',
            type: 'hidden',
            name: 'routing_tag',
            value: leadRouting.routingTag
        });

        var existingField = $('#routing-tag');
        if ($(existingField).length) {
            $(existingField).replaceWith(tagField);
        } else {
            $(tagField).appendTo(form);
        }

        if (!$('#routing-tag').replaceWith(tagField)) {
            $(tagField).appendTo(form);
        }
    }
    
    if (leadRouting && leadRouting.hasOwnProperty('routingNote')) {
        var noteField = $('<input>').attr({
            id: 'routing-note',
            type: 'hidden',
            name: 'routing_note',
            value: leadRouting.routingNote
        });

        var hasNoteField = $('#routing-note');
        if ($(hasNoteField).length) {
            $(hasNoteField).replaceWith(noteField);
        } else {
            $(noteField).appendTo(form);
        }
    }

    form.on('submit', function () {
        sessionStorage.removeItem('lead_routing');
    });
});

$('#login_modal').on('shown.bs.modal', function () {

    $(this).trigger('addLrTag');
});
 