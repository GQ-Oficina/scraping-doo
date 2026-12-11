/**
 * vow login
 */
(function ($, window, document, undefined) {

    var soldToggle = $('input[name="sold"]');
    var statusSelectorOption;
    var statusSelectorBtn;
    var statusSelector = $('#status-selector');
    if(statusSelector) {
        statusSelectorOption = $('[data-id="status-selector"] > span.filter-option')
        statusSelectorBtn = $('[data-id="status-selector"]');
    }
    var vowLoginModal = ('#vowLoginModal');
    var vowPendingModal = ('#vowPendingModal');
    var vowUpdateEmailModal = ('#vowUpdateEmailModal');
    var accessMethod = Cookies.get('vow_access_method');
    var vowPendingLeadId = Cookies.get('vow_pending');
    var vowStatus = {
        VALID: Cookies.get('has_vow_access') >= Math.floor(Date.now() / 1000),
        EXPIRED: Cookies.get('has_vow_access') < Math.floor(Date.now() / 1000),
        PENDING: vowPendingLeadId !== undefined,
        props: {
            expired: {
                title: 'Your Access Has Expired - Regain Access Now'
            }
        }
    };

    if (!vowStatus.VALID && sessionStorage.getItem('show_vow_success_modal')) {
        $(vowPendingModal).modal();
    }
    sessionStorage.removeItem('show_vow_success_modal');

    if(soldToggle) {
        if( statusSelector && soldToggle.is(':checked') ) {
            statusSelector.attr('disabled', 'disabled');
            statusSelectorOption.text('Not Available In Sold Mode');
            statusSelectorBtn.css({background: '#ccc'});
        }
        $(soldToggle).on('change', function () {

            var isChecked = $(this).is(":checked");
            var restrictSold = $(this).data('restrict_sold');

            if(isChecked) {
                if(statusSelector) {
                    statusSelector.attr('disabled', 'disabled');
                    statusSelectorOption.text('Not Available In Sold Mode');
                    statusSelectorBtn.css({background: '#ccc'});
                }
            } else if(!isChecked){
                statusSelector.removeAttr('disabled');
                statusSelectorOption.text('Status');
                statusSelectorBtn.css({background: 'transparent'});
            }

            if (restrictSold && vowStatus.PENDING && !vowStatus.VALID && isChecked) {

                $(this).prop('checked', false);

                var modal = $(vowPendingModal).modal();

            } else if (restrictSold && !vowStatus.VALID && isChecked) {
                $(this).prop('checked', false);

                var modal = $(vowLoginModal).modal();
                if (vowStatus.EXPIRED) {
                    $(modal).find('#vow-login-title').text(vowStatus.props.expired.title);
                }

            }
        
        });
    }

    /**
     * lead is not logged in
     * has vow access
     * show login
     */

    $('body').on('click', '.vow-modal-trigger', function (e) {
        e.stopImmediatePropagation();
        if (vowStatus.VALID) {
            $('#login_modal').modal();
        } else if (accessMethod) {
            
            var modal = $(vowPendingModal).modal();

        } else if (!vowStatus.VALID) {
            
            var modal = $(vowLoginModal).modal();
            
            if (vowStatus.EXPIRED) {
                $(modal).find('#vow-login-title').text(vowStatus.props.expired.title);
            }
        }
    });

    $('#vow-login').on('submit', function (e) {

        $('#vowSubmitButton').html('Sending <i class="fa fa-refresh fa-spin"></i>').prop('disabled', true);
        let backTo = '/index.php';

        if (window.location.pathname === '/index.php') {
            backTo = window.location.pathname + '?' + $('#listing_search_form').serialize() + '&sold=1';
        } else if (window.location.pathname === '/details.php') {
            backTo = window.location.pathname + '/' + window.location.search;
        }
        $('#vow-login input[name=backto]').val(backTo);
        $('#vow-update input[name=backto]').val(backTo);
        
        sessionStorage.setItem('show_vow_success_modal', '1');
        Cookies.set('vow_back_to', backTo);
    });

    $('#pending-open-update-email-button').on('click', function (e) {

        modal = $(vowUpdateEmailModal).modal();

    });

    $('#update-email-back-button').on('click', function (e) {

        modal = $(vowPendingModal).modal();

    });

    $('#pending-button').on('click', function (e) {

        $.ajax({
            button: $(this),
            modal: vowPendingModal,
            url: location.protocol + '//' + location.host + '/ajax.php',
            method: 'POST',
            data: {
                action: 'resend_vow',
                lead_id: vowPendingLeadId,
                vow_access_method: accessMethod
            },
            beforeSend: function () {
                $(this.button).html('Sending <i class="fa fa-refresh fa-spin"></i>').prop('disabled', true);
            },
            success: function (data) {
                $(this.modal).modal('hide');
                if (data === 'success') {
                    messageAlert('Email was successfully sent', 'success');
                } else if (data === 'error') {
                    $(vowLoginModal).modal();
                    $('#vow-login-title').after('<span style="color:red">There was an error, please submit another access request</span>');
                }
                $(this.button).html('Re-send the verification email').prop('disabled', false);
            }
        });
    });

    $('#update-vow-email-button').on('click', function (e) {

        $.ajax({
            button: $(this),
            modal: vowUpdateEmailModal,
            url: location.protocol + '//' + location.host + '/ajax.php',
            method: 'POST',
            data: {
                action: 'update_email_vow',
                lead_id: vowPendingLeadId,
                vow_access_method: accessMethod,
                vow_updated_email: $('#vow-email-updated').val()
            },
            beforeSend: function () {
                $(this.button).html('Updating <i class="fa fa-refresh fa-spin"></i>').prop('disabled', true);
            },
            success: function (data) {
                $(this.modal).modal('hide');
                if (data === 'success') {
                    messageAlert('Email address was successfully updated', 'success');
                } else if (data === 'error') {
                    $(vowLoginModal).modal();
                    $('#vow-login-title').after('<span style="color:red">There was an error, please submit another access request</span>');
                }
                $(this.button).html('Re-send the verification email').prop('disabled', false);
            }
        });
    });

})(jQuery, window, document);