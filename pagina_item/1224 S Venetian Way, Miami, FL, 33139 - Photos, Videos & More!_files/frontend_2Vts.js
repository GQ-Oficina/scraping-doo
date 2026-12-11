function change_page_language(language) {
    window.location.href = '/language.php?lang=' + language;
}

if ($('#clickWrapModal') && localStorage.getItem('click_wrap_agreement') !== 'accepted') {
    $('#clickWrapModal').modal({
        show: true,
        keyboard: false,
        backdrop: 'static'
    }).on('click', '#click_wrap_accepted', function () {
        localStorage.setItem('click_wrap_agreement', 'accepted');
    });
}

const declinedText = sessionStorage.getItem('declinedText') || null
$('#textOnModal').exists(function () {

    const textOnModal = $(this)

    if ($(textOnModal).data('text_consent') === 1 && !declinedText) {
        $(textOnModal).modal({
            show: true
        }).on('click', '#accept-text-button', function () {
            if($('#text-consent-checkbox').prop('checked')) {
                if ($(this).data('lead_id')) {
                    $.ajax({
                        button: $(this),
                        modal: textOnModal,
                        url: location.protocol + '//' + location.host + '/ajax.php',
                        method: 'POST',
                        data: {
                            action: 'set_consent',
                            lead_id: $(this).data('lead_id'),
                            gave_consent: true,
                        },
                        beforeSend: function () {
                            $(this.button).html('Sending <i class="fa fa-refresh fa-spin"></i>').prop('disabled', true);
                        },
                        success: function (data) {
                            $(this.modal).modal('hide')
                            $(textOnModal).data('text_consent', 0)
                        }
                    });
                }
            } else {
                $('#text-consent-alert').show();
            }
        }).on('hidden.bs.modal', function () {
            sessionStorage.setItem('declinedText', 'true')
        });
    }
});

// NW MLS Types Searched Modal functionality
window.showNWMLSTypesSearchedModal = function() {
    $('#NWMLSTypesSearchedModal').modal('show');
};
